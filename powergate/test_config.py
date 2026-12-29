#!/usr/bin/env python3
"""Configuration tests: env files, precedence, and every validation message.

The gate used to accept nonsense silently (a port above 65535, thresholds in
the wrong order, an empty endpoint) and only fail later. These tests pin the
messages an operator actually reads.
"""

import json
import os
import tempfile
import unittest

import config


def write_env(text):
    handle = tempfile.NamedTemporaryFile("w", suffix=".env", delete=False, encoding="utf-8")
    with handle:
        handle.write(text)
    return handle.name


BASE = {
    "POWERGATE_MODE": "on",
    "ENERGY_ENDPOINT": "http://127.0.0.1:9100/energy",
}


class EnvFileTest(unittest.TestCase):
    def test_parses_comments_quotes_export_and_crlf(self):
        path = write_env(
            "# comment\n"
            "\n"
            "export ENERGY_TTL=12\r\n"
            'POLICY_JSON={"reserve_w": 0}\n'
            "ENERGY_ENDPOINT=http://box:9100/energy\n"
        )
        self.addCleanup(os.unlink, path)
        values = config.read_env_file(path)
        self.assertEqual(values["ENERGY_TTL"], "12")
        self.assertEqual(values["POLICY_JSON"], '{"reserve_w": 0}')
        self.assertEqual(values["ENERGY_ENDPOINT"], "http://box:9100/energy")

    def test_a_bad_line_is_reported_with_its_number(self):
        path = write_env("GOOD=1\nthis line has no equals\n")
        self.addCleanup(os.unlink, path)
        with self.assertRaises(config.ConfigError) as caught:
            config.read_env_file(path)
        self.assertIn(":2:", str(caught.exception))

    def test_the_environment_wins_over_the_file(self):
        path = write_env("ENERGY_TTL=99\n")
        self.addCleanup(os.unlink, path)
        environ = dict(BASE)
        for key, value in config.read_env_file(path).items():
            environ.setdefault(key, value)
        environ["ENERGY_TTL"] = "5"           # what a shell override looks like
        self.assertEqual(config.load(environ).ttl, 5.0)


class ValidationTest(unittest.TestCase):
    def load(self, **overrides):
        environ = dict(BASE)
        environ.update({key: str(value) for key, value in overrides.items()})
        return config.load(environ)

    def problems(self, **overrides):
        with self.assertRaises(config.ConfigError) as caught:
            self.load(**overrides)
        return caught.exception.problems

    def test_valid_configuration_is_described(self):
        settings = self.load()
        self.assertEqual(settings.mode, "on")
        self.assertEqual(settings.port, 8091)
        self.assertEqual(settings.listen_backlog, 32)
        text = config.describe(settings)
        self.assertIn("powergate config ok", text)
        self.assertIn("http://127.0.0.1:9100/energy", text)
        self.assertIn("bypass          disabled", text)

    def test_listener_backlog_is_a_positive_socket_integer(self):
        settings = self.load(POWERGATE_LISTEN_BACKLOG=48)
        self.assertEqual(settings.listen_backlog, 48)
        self.assertIn("listen backlog  48", config.describe(settings))
        for value in (0, 3.5, 2**31):
            with self.subTest(value=value):
                self.assertIn("POWERGATE_LISTEN_BACKLOG", self.problems(
                    POWERGATE_LISTEN_BACKLOG=value)[0])

    def test_context_count_timeout_is_a_bounded_number_of_seconds(self):
        self.assertEqual(self.load().context_count_timeout_s, 5.0)
        settings = self.load(POWERGATE_CONTEXT_COUNT_TIMEOUT_S=12.5)
        self.assertEqual(settings.context_count_timeout_s, 12.5)
        self.assertIn("context count   timeout 12.5s", config.describe(settings))
        for value in ("0", "-1", "nan", "slow"):
            with self.subTest(value=value):
                self.assertTrue(any("POWERGATE_CONTEXT_COUNT_TIMEOUT_S" in problem
                                    for problem in self.problems(
                                        POWERGATE_CONTEXT_COUNT_TIMEOUT_S=value)))

    def test_gating_on_without_an_endpoint_is_an_error(self):
        environ = {"POWERGATE_MODE": "on"}
        with self.assertRaises(config.ConfigError) as caught:
            config.load(environ)
        self.assertIn("ENERGY_ENDPOINT is required", str(caught.exception))

    def test_bypass_mode_needs_no_endpoint(self):
        settings = config.load({"POWERGATE_MODE": "off"})
        self.assertEqual(settings.mode, "off")
        self.assertIn("gating bypassed", config.describe(settings))

    def test_every_problem_is_reported_at_once(self):
        problems = self.problems(POWERGATE_PORT="99999",
                                 ENERGY_TTL="30", ENERGY_STALE_MAX="10")
        self.assertEqual(len(problems), 2)
        self.assertTrue(any("65535" in p for p in problems))
        self.assertTrue(any("must not exceed" in p for p in problems))

    def test_a_non_numeric_port_does_not_crash_the_check(self):
        problems = self.problems(POWERGATE_PORT="eighty")
        self.assertTrue(any("POWERGATE_PORT must be a number" in p for p in problems))

    def test_threshold_order_is_explained(self):
        problems = self.problems(
            POLICY_JSON='{"small_threshold_w": 900, "large_threshold_w": 100}')
        self.assertTrue(any("must ascend" in p for p in problems))

    def test_unknown_policy_keys_are_rejected(self):
        problems = self.problems(POLICY_JSON='{"reserve_w": 10, "resevre_w": 10}')
        self.assertTrue(any("unknown policy keys: resevre_w" in p for p in problems))

    def test_model3d_requires_configured_power_slots_and_a_loopback_worker(self):
        dust = {"base": "http://127.0.0.1:8096/v1", "capability": "model3d",
                "models": ["dust-9b"], "draw_w": 35, "max_inflight": 1}
        text = {"base": "http://127.0.0.1:8090/v1", "capability": "text"}
        valid = self.load(CHANNELS_JSON=json.dumps({"dust": dust, "text": text}))
        self.assertEqual(valid.default_channel().name, "text")
        self.assertFalse(valid.routes_model("dust-9b"))
        multi = self.load(CHANNELS_JSON=json.dumps({
            "alpha": {"base": "http://127.0.0.1:8088/v1", "capability": "text", "models": ["alpha-m"]},
            "text": text,
        }))
        self.assertEqual(multi.default_channel().name, "text")
        self.assertEqual(multi.route_for("unconfigured-model"), ("text", "unconfigured-model"))
        for override in ({"base": "http://worker.invalid/v1"}, {"draw_w": 0},
                         {"max_inflight": 0}, {"models": []}):
            with self.subTest(override=override):
                problems = self.problems(CHANNELS_JSON=json.dumps(
                    {"dust": dict(dust, **override), "text": text}))
                self.assertTrue(any("model3d requires a loopback worker" in p for p in problems))
        problems = self.problems(CHANNELS_JSON=json.dumps({"dust": dust, "text": text}),
                                 MODEL_SMALL="dust-9b")
        self.assertTrue(any("overlap ordinary chat names" in p for p in problems))

    def test_token_caps_are_sanity_checked(self):
        for field in ("large_max_tokens", "model3d_max_tokens"):
            problems = self.problems(POLICY_JSON=json.dumps({field: 32769}))
            self.assertTrue(any(field + " must be between 1 and 32768" in p for p in problems))

    def test_tunnel_groups_default_to_local_and_shared_aliases_must_agree(self):
        text = {"base": "http://127.0.0.1:8080/v1", "capability": "text"}
        dust = {"base": "http://127.0.0.1:8096/v1", "capability": "model3d",
                "models": ["dust-9b"], "draw_w": 35, "max_inflight": 1}
        table = {"text": text, "dust": dust}
        settings = self.load(CHANNELS_JSON=json.dumps(table))
        self.assertEqual(settings.channels["dust"].physical_group, "local")
        self.assertEqual(settings.channels["dust"].physical_group,
                         settings.channels["text"].physical_group)
        dust["host_group"] = "edge-compute"
        settings = self.load(CHANNELS_JSON=json.dumps(table))
        self.assertEqual(settings.channels["dust"].physical_group, "edge-compute")
        dust["base"] = text["base"]
        problems = self.problems(CHANNELS_JSON=json.dumps(table))
        self.assertTrue(any("host_group conflicts with a shared endpoint" in p for p in problems))
        dust["host_group"] = ["edge-compute"]
        problems = self.problems(CHANNELS_JSON=json.dumps(table))
        self.assertTrue(any("host_group must be a lowercase host label" in p for p in problems))

    def test_nonfinite_or_mistyped_policy_values_are_not_permissions(self):
        problems = self.problems(POLICY_JSON='{"allow_cheap_grid":"false","reserve_w":NaN}',
                                 ENERGY_STALE_MAX="inf")
        self.assertTrue(any("allow_cheap_grid must be a boolean" in p for p in problems))
        self.assertTrue(any("reserve_w must be a finite number" in p for p in problems))
        self.assertTrue(any("ENERGY_STALE_MAX must be finite" in p for p in problems))

    def test_a_short_bypass_token_is_an_error_and_a_medium_one_a_warning(self):
        self.assertTrue(any("at least 12" in p for p in self.problems(BYPASS_TOKEN="short")))
        settings = self.load(BYPASS_TOKEN="fifteen-chars-x")
        self.assertEqual(settings.bypass, "fifteen-chars-x")
        self.assertTrue(any("shorter than 16" in w for w in settings.warnings))

    def test_the_bypass_token_is_never_printed(self):
        settings = self.load(BYPASS_TOKEN="a-very-long-operator-secret")
        self.assertNotIn("a-very-long-operator-secret", config.describe(settings))
        self.assertIn("set (%d chars)" % len(settings.bypass), config.describe(settings))


if __name__ == "__main__":
    unittest.main()


class ChannelTest(unittest.TestCase):
    def test_worker_timeout_does_not_override_the_energy_exporter_timeout(self):
        settings = config.load(dict(
            BASE, ENERGY_TIMEOUT="2.5", CHANNELS_JSON=json.dumps({
                "text": {"base": "http://primary/v1", "capability": "text", "timeout_s": 120},
            })))
        self.assertEqual(settings.timeout, 2.5)
        self.assertEqual(settings.channels["text"].timeout, 120)

    def test_pool_members_need_known_capacity_and_a_measured_draw(self):
        primary = {"base": "http://primary/v1", "capability": "text",
                   "draw_w": 20, "max_inflight": 2}
        peer = {"base": "http://peer/v1", "capability": "text",
                "draw_w": 15, "max_inflight": 1, "models": ["peer"]}
        env = dict(BASE, MODEL_SMALL="text:tiny",
                   MODEL_POOLS_JSON='{"small":[{"model":"edge:peer","tools":["current_time"]}]}')
        settings = config.load(dict(
            env, CHANNELS_JSON=json.dumps({"text": primary, "edge": peer})))
        self.assertEqual(settings.model_pools["small"][0].tools, ("current_time",))
        self.assertEqual(settings.model_pools["small"][0].floor, "small")
        self.assertFalse(settings.model_pools["small"][0].text_only)
        for invalid in (dict(peer, max_inflight=False), dict(peer, draw_w=0),
                        dict(peer, draw_w=float("nan")), dict(peer, models=[]),
                        dict(peer, max_inflight=0)):
            with self.subTest(peer=invalid), self.assertRaises(config.ConfigError):
                config.load(dict(env, CHANNELS_JSON=json.dumps({
                    "text": primary, "edge": invalid})))

    def test_pool_member_metadata_and_wider_peer_draw(self):
        primary = {"base": "http://primary/v1", "capability": "text",
                   "draw_w": 20, "max_inflight": 2}
        peer = {"base": "http://peer/v1", "capability": "text",
                "draw_w": 25, "max_inflight": 1, "models": ["peer"]}
        env = dict(BASE, MODEL_SMALL="text:tiny",
                   MODEL_POOLS_JSON=json.dumps(
                       {"small": [{"model": "edge:peer", "quality_rank": 1,
                                   "floor": "large", "role": "text"}]}))
        settings = config.load(dict(
            env, CHANNELS_JSON=json.dumps({"text": primary, "edge": peer})))
        member = settings.model_pools["small"][0]
        self.assertEqual(member.quality_rank, 1)
        self.assertEqual(member.floor, "large")
        self.assertEqual(member.role, "text")

    def test_pool_member_rejects_explicit_empty_or_null_optional_fields(self):
        primary = {"base": "http://primary/v1", "capability": "text",
                   "draw_w": 20, "max_inflight": 2, "models": ["tiny"]}
        peer = {"base": "http://peer/v1", "capability": "text",
                "draw_w": 15, "max_inflight": 1, "models": ["peer"]}
        base_env = dict(
            BASE,
            MODEL_SMALL="text:tiny",
            MODEL_LARGE="edge:peer",
            CHANNELS_JSON=json.dumps({"text": primary, "edge": peer}),
        )

        # Omitted optional fields remain valid in both pools and aliases.
        ok = config.load(dict(
            base_env,
            MODEL_POOLS_JSON=json.dumps({"aliases": {"fleet": [{"model": "edge:peer"}]}}),
        ))
        member = ok.model_aliases["fleet"].members[0]
        self.assertIsNone(member.quality_rank)
        self.assertEqual(member.floor, "")
        self.assertEqual(member.role, "text")

        bad_cases = [
            ({"floor": ""}, "floor"),
            ({"floor": None}, "floor"),
            ({"floor": False}, "floor"),
            ({"floor": "medium"}, "floor"),
            ({"role": ""}, "role"),
            ({"role": "   "}, "role"),
            ({"role": " text "}, "role"),
            ({"role": None}, "role"),
            ({"quality_rank": None}, "quality_rank"),
            ({"quality_rank": -1}, "quality_rank"),
            ({"quality_rank": True}, "quality_rank"),
            ({"quality_rank": 1.5}, "quality_rank"),
        ]
        for extra, expected in bad_cases:
            with self.subTest(extra=extra), self.assertRaisesRegex(config.ConfigError, expected):
                config.load(dict(
                    base_env,
                    MODEL_POOLS_JSON=json.dumps(
                        {"aliases": {"fleet": [{"model": "edge:peer", **extra}]}}
                    ),
                ))

        for bad_aliases in (None, []):
            with self.subTest(aliases=bad_aliases), self.assertRaisesRegex(
                config.ConfigError, "aliases must be an object"
            ):
                config.load(dict(
                    base_env,
                    MODEL_POOLS_JSON=json.dumps({"aliases": bad_aliases}),
                ))

    def test_an_alias_names_workers_of_different_strength(self):
        """An alias is an ordered list; its members need no shared budget."""
        strong = {"base": "http://strong/v1", "capability": "text",
                  "draw_w": 35, "max_inflight": 2, "models": ["big"]}
        weak = {"base": "http://weak/v1", "capability": "text",
                "draw_w": 5, "max_inflight": 1, "models": ["small"]}
        env = dict(BASE, MODEL_SMALL="text:tiny",
                   MODEL_POOLS_JSON=json.dumps({"aliases": {"fleet": [
                       {"model": "strong:big"}, {"model": "weak:small"}]}}))
        settings = config.load(dict(env, CHANNELS_JSON=json.dumps({
            "text": {"base": "http://primary/v1", "capability": "text",
                     "draw_w": 20, "max_inflight": 1},
            "strong": strong, "weak": weak})))
        alias = settings.model_aliases["fleet"]
        self.assertEqual([member.model for member in alias.members],
                         ["strong:big", "weak:small"])

    def test_an_alias_needs_a_name_of_its_own_and_known_workers(self):
        env = dict(BASE, MODEL_SMALL="text:tiny",
                   CHANNELS_JSON=json.dumps({
                       "text": {"base": "http://primary/v1", "capability": "text",
                                "draw_w": 20, "max_inflight": 1, "models": ["tiny"]},
                       "weak": {"base": "http://weak/v1", "capability": "text",
                                "draw_w": 5, "max_inflight": 1, "models": ["small"]}}))

        def load_alias(model="", **rest):
            return config.load(dict(env, MODEL_POOLS_JSON=json.dumps(
                {"aliases": {"fleet": [dict(model=model, **rest)] if model else []}})))

        with self.assertRaisesRegex(config.ConfigError, "neither a tier nor a model"):
            config.load(dict(env, MODEL_POOLS_JSON=json.dumps(
                {"aliases": {"tiny": [{"model": "weak:small"}]}})))
        with self.assertRaisesRegex(config.ConfigError, "non-empty list"):
            config.load(dict(env, MODEL_POOLS_JSON=json.dumps(
                {"aliases": {"fleet": []}})))
        with self.assertRaisesRegex(config.ConfigError, "distinct configured text route"):
            load_alias(model="weak:unknown")
        with self.assertRaisesRegex(config.ConfigError, "distinct configured text route"):
            config.load(dict(env, MODEL_POOLS_JSON=json.dumps(
                {"aliases": {"fleet": [{"model": "weak:small"}, {"model": "weak:small"}]}})))

    def test_text_only_peer_flag_requires_boolean_and_no_forced_tools(self):
        primary = {"base": "http://primary/v1", "capability": "text",
                   "draw_w": 20, "max_inflight": 2}
        peer = {"base": "http://peer/v1", "capability": "text",
                "draw_w": 15, "max_inflight": 1, "models": ["peer"]}
        env = dict(BASE, MODEL_SMALL="text:tiny",
                   CHANNELS_JSON=json.dumps({"text": primary, "edge": peer}))

        def load_member(**member):
            return config.load(dict(env, MODEL_POOLS_JSON=json.dumps(
                {"small": [{"model": "edge:peer", **member}]})))

        self.assertTrue(load_member(text_only=True).model_pools["small"][0].text_only)
        self.assertFalse(load_member(text_only=False, tools=["current_time"])
                         .model_pools["small"][0].text_only)
        for invalid in ("true", 1, 0, None, []):
            with self.subTest(invalid=invalid), self.assertRaisesRegex(config.ConfigError, "text_only"):
                load_member(text_only=invalid)
        with self.assertRaisesRegex(config.ConfigError, "cannot be enabled with forced tools"):
            load_member(text_only=True, tools=["current_time"])

    def load(self, env):
        merged = dict(BASE)
        merged.update(env)
        return config.load(merged)

    def test_without_channels_json_the_upstream_is_the_whole_table(self):
        settings = self.load({})
        self.assertEqual(list(settings.channels), ["text"])
        self.assertEqual(settings.routes["qwen3.5-4b"], ("text", "qwen3.5-4b"))

    def test_unset_tier_models_are_named_in_a_warning(self):
        settings = self.load({})
        self.assertTrue(any("MODEL_SMALL is not set" in w for w in settings.warnings))
        self.assertTrue(any("MODEL_LARGE is not set" in w for w in settings.warnings))
        explicit = self.load({"MODEL_SMALL": "qwen3.5-4b",
                              "MODEL_LARGE": "mlx-community/gemma-4-12B-it-4bit"})
        self.assertFalse(any("MODEL_SMALL is not set" in w for w in explicit.warnings))

    def test_aliases_route_by_channel_prefix(self):
        settings = self.load({
            "CHANNELS_JSON": '{"text":{"base":"http://a/v1","capability":"text"},'
                             '"worker":{"base":"http://b/v1","capability":"text"},'
                             '"vision":{"base":"http://c/v1","capability":"vision"},'
                             '"voice":{"base":"http://d","capability":"voice"}}',
            "MODEL_LARGE": "worker:big",
            "MODEL_VISION": "vision:vl",
            "MODEL_VOICE": "voice:chain",
        })
        self.assertEqual(settings.route_for("big"), ("worker", "big"))
        self.assertEqual(settings.route_for("vl"), ("vision", "vl"))
        self.assertEqual(settings.vision_model, "vl")
        self.assertEqual(settings.voice_model, "chain")

    def test_voice_alias_is_the_honest_name(self):
        settings = self.load({"CHANNELS_JSON":
                              '{"text":{"base":"http://a/v1","capability":"text"},'
                              '"voice":{"base":"http://d","capability":"voice"}}',
                              "VOICE_ALIAS": "voice:chain"})
        self.assertEqual(settings.voice_model, "chain")
        self.assertTrue(all("MODEL_VOICE" not in w for w in settings.warnings))

    def test_model_voice_still_binds_but_warns(self):
        # household files are sacred: an old env must not break, only speak up
        settings = self.load({"CHANNELS_JSON":
                              '{"text":{"base":"http://a/v1","capability":"text"},'
                              '"voice":{"base":"http://d","capability":"voice"}}',
                              "MODEL_VOICE": "voice:chain"})
        self.assertEqual(settings.voice_model, "chain")
        self.assertTrue(any("VOICE_ALIAS" in w for w in settings.warnings))

    def test_channel_models_register_verbatim_routes(self):
        settings = self.load({
            "CHANNELS_JSON": '{"text":{"base":"http://a/v1","capability":"text"},'
                             '"npu":{"base":"http://n/v1","capability":"vision",'
                             '"models":["ax-vision"]}}',
            "MODEL_VISION": "npu:ax-vision",
        })
        self.assertEqual(settings.route_for("ax-vision"), ("npu", "ax-vision"))
        self.assertEqual(settings.models.get("ax-vision"), "ax-vision")
        self.assertEqual(settings.vision_model, "ax-vision")

    def test_on_demand_marking_requires_a_boolean_and_defaults_to_resident(self):
        channel = {"base": "http://local/v1", "capability": "text"}

        def load_channel(entry):
            return self.load({"CHANNELS_JSON": json.dumps({"text": entry})}).channels["text"]

        self.assertFalse(load_channel(channel).on_demand)
        self.assertFalse(load_channel(dict(channel, on_demand=False)).on_demand)
        self.assertTrue(load_channel(dict(channel, on_demand=True)).on_demand)
        for invalid in ("true", 1, None):
            with self.subTest(on_demand=invalid), self.assertRaisesRegex(config.ConfigError, "on_demand"):
                load_channel(dict(channel, on_demand=invalid))

    def test_channel_models_must_be_a_list_of_names(self):
        with self.assertRaises(config.ConfigError) as caught:
            self.load({"CHANNELS_JSON":
                       '{"text":{"base":"http://a/v1","capability":"text"},'
                       '"npu":{"base":"http://n/v1","capability":"vision",'
                       '"models":"ax-vision"}}',
                       "MODEL_VISION": "npu:vl"})
        self.assertTrue(any("models must be a list" in p
                            for p in caught.exception.problems))

    def test_a_channel_model_clashes_with_an_alias(self):
        with self.assertRaises(config.ConfigError) as caught:
            self.load({
                "CHANNELS_JSON": '{"text":{"base":"http://a/v1","capability":"text"},'
                                 '"npu":{"base":"http://n/v1","capability":"vision",'
                                 '"models":["shared"]}}',
                "MODEL_SMALL": "shared",
                "MODEL_VISION": "npu:vl",
            })
        self.assertTrue(any("already routed" in p for p in caught.exception.problems))

    def test_channel_draw_w_is_parsed_and_validated(self):
        settings = self.load({
            "CHANNELS_JSON": '{"text":{"base":"http://a/v1","capability":"text",'
                             '"draw_w":15.4}}'})
        self.assertEqual(settings.channels["text"].draw_w, 15.4)
        with self.assertRaises(config.ConfigError) as caught:
            self.load({"CHANNELS_JSON":
                       '{"text":{"base":"http://a/v1","capability":"text",'
                       '"draw_w":-1}}'})
        self.assertTrue(any("draw_w" in p for p in caught.exception.problems))

    def test_budget_without_a_measured_draw_warns_per_channel(self):
        settings = self.load({
            "CHANNELS_JSON": '{"text":{"base":"http://a/v1","capability":"text"},'
                             '"worker":{"base":"http://w/v1","capability":"text",'
                             '"draw_w":15}}',
            "POLICY_JSON": '{"background_energy_budget_wh": 20}',
        })
        self.assertTrue(any("no draw_w" in w for w in settings.warnings))
        self.assertFalse(any("worker" in w for w in settings.warnings
                             if "draw_w" in w))

    def test_an_anomalous_policy_key_is_rejected(self):
        with self.assertRaises(config.ConfigError) as caught:
            self.load({"POLICY_JSON": '{"background_energy_budget_wh": -3}'})
        self.assertTrue(any("background_energy_budget_wh" in p
                            for p in caught.exception.problems))

    def test_a_voice_channel_without_an_alias_is_an_error(self):
        with self.assertRaises(config.ConfigError) as caught:
            self.load({"CHANNELS_JSON":
                       '{"text":{"base":"http://a/v1","capability":"text"},'
                       '"voice":{"base":"http://d","capability":"voice"}}'})
        self.assertTrue(any("MODEL_VOICE" in p for p in caught.exception.problems))

    def test_unknown_capability_and_base_are_rejected(self):
        with self.assertRaises(config.ConfigError) as caught:
            self.load({"CHANNELS_JSON":
                       '{"x":{"base":"ftp://a","capability":"cloud"}}'})
        problems = caught.exception.problems
        self.assertTrue(any("capability" in p for p in problems))

    def test_an_alias_may_not_point_at_the_wrong_capability(self):
        with self.assertRaises(config.ConfigError) as caught:
            self.load({
                "CHANNELS_JSON": '{"text":{"base":"http://a/v1","capability":"text"},'
                                 '"voice":{"base":"http://d","capability":"voice"}}',
                "MODEL_SMALL": "voice:chain",
            })
        self.assertTrue(any("needs text" in p for p in caught.exception.problems))

    def test_several_text_channels_need_a_default(self):
        with self.assertRaises(config.ConfigError) as caught:
            self.load({"CHANNELS_JSON":
                       '{"one":{"base":"http://a/v1","capability":"text"},'
                       '"two":{"base":"http://b/v1","capability":"text"}}'})
        self.assertTrue(any("named 'text'" in p for p in caught.exception.problems))

    def test_channel_default_flag_allows_non_text_named_default_and_validates_strictly(self):
        channels = {
            "gpu-text": {"base": "http://127.0.0.1:8188/v1", "capability": "text",
                         "host_group": "fluxibri-server", "models": ["gpu-m"],
                         "draw_w": 180, "max_inflight": 2},
            "mac-text": {"base": "http://127.0.0.1:8090/v1", "capability": "text",
                         "default": True, "models": ["mac-m"],
                         "draw_w": 35, "max_inflight": 1},
            "pi-voice": {"base": "http://192.0.2.14:8085", "capability": "voice",
                         "io_host_group": "pi", "draw_w": 10},
        }
        settings = self.load({
            "CHANNELS_JSON": json.dumps(channels),
            "MODEL_SMALL": "gpu-text:gpu-m",
            "MODEL_LARGE": "mac-m",
            "VOICE_ALIAS": "pi-voice:chain",
        })
        self.assertEqual(settings.default_channel().name, "mac-text")
        self.assertEqual(settings.upstream, "http://127.0.0.1:8090/v1")
        self.assertEqual(settings.route_for("unconfigured-model"), ("mac-text", "unconfigured-model"))
        self.assertEqual(settings.route_for("mac-m"), ("mac-text", "mac-m"))
        self.assertEqual(settings.swarm_members()[0].model, "mac-text:mac-m")
        # Voice keeps physical_group == "local" (Mac image<->voice exclusion) while io_host_group == "pi".
        self.assertEqual(settings.channels["pi-voice"].physical_group, "local")
        self.assertEqual(settings.channels["pi-voice"].io_host_group, "pi")

        # Explicit default=true takes precedence even if another text channel is named "text".
        precedence = self.load({
            "CHANNELS_JSON": json.dumps({
                "text": {"base": "http://127.0.0.1:8088/v1", "capability": "text", "models": ["legacy-m"]},
                "mac-text": {"base": "http://127.0.0.1:8090/v1", "capability": "text", "default": True, "models": ["mac-m"]},
            }),
            "MODEL_SMALL": "text:legacy-m",
            "MODEL_LARGE": "mac-m",
        })
        self.assertEqual(precedence.default_channel().name, "mac-text")
        self.assertEqual(precedence.route_for("mac-m"), ("mac-text", "mac-m"))

        # Two text channels with default=true must fail closed.
        with self.assertRaisesRegex(config.ConfigError, "at most one text channel"):
            self.load({
                "CHANNELS_JSON": json.dumps({
                    "mac-text": {"base": "http://127.0.0.1:8090/v1", "capability": "text", "default": True},
                    "gpu-text": {"base": "http://127.0.0.1:8188/v1", "capability": "text", "default": True},
                })
            })

        # default is rejected on non-text capabilities (both True and False).
        for cap, extra in (
            ("vision", {"default": True}),
            ("vision", {"default": False}),
            ("voice", {"default": True}),
            ("image", {"default": True, "models": ["flux"], "draw_w": 30, "max_inflight": 1}),
            ("model3d", {"default": True, "models": ["mesh"], "draw_w": 30, "max_inflight": 1}),
        ):
            with self.subTest(capability=cap, extra=extra):
                with self.assertRaisesRegex(config.ConfigError, "only allowed on text"):
                    self.load({
                        "CHANNELS_JSON": json.dumps({
                            "text": {"base": "http://127.0.0.1:8090/v1", "capability": "text"},
                            "other": {"base": "http://127.0.0.1:8094/v1", "capability": cap, **extra},
                        }),
                        "MODEL_VISION": "other:vl" if cap == "vision" else "",
                        "VOICE_ALIAS": "other:chain" if cap == "voice" else "",
                    })

        # Non-boolean default values fail closed.
        for bad in ("true", 1, 0, None, []):
            with self.subTest(default=bad):
                with self.assertRaisesRegex(config.ConfigError, "default must be a boolean"):
                    self.load({
                        "CHANNELS_JSON": json.dumps({
                            "text": {"base": "http://127.0.0.1:8090/v1", "capability": "text", "default": bad},
                        })
                    })

    def test_channel_io_host_group_validation_and_local_override(self):
        # Tunneled voice over loopback still reports explicit io_host_group="pi" and physical_group="local".
        settings = self.load({
            "CHANNELS_JSON": json.dumps({
                "text": {"base": "http://127.0.0.1:8090/v1", "capability": "text"},
                "pi-voice": {"base": "http://127.0.0.1:18085", "capability": "voice",
                             "io_host_group": "pi"},
                "local-io": {"base": "http://192.0.2.20:8080/v1", "capability": "text",
                             "io_host_group": "local"},
            }),
            "VOICE_ALIAS": "pi-voice:chain",
        })
        self.assertEqual(settings.channels["pi-voice"].physical_group, "local")
        self.assertEqual(settings.channels["pi-voice"].io_host_group, "pi")
        self.assertEqual(settings.channels["local-io"].io_host_group, "")

        for bad in ("", "Bad Group", "-leading", "a" * 64, None, 123, True, ["pi"]):
            with self.subTest(io_host_group=bad):
                with self.assertRaisesRegex(config.ConfigError, "io_host_group must be a lowercase host label"):
                    self.load({
                        "CHANNELS_JSON": json.dumps({
                            "text": {"base": "http://127.0.0.1:8090/v1", "capability": "text",
                                     "io_host_group": bad},
                        })
                    })

    def test_channel_headers_are_accepted_and_bad_ones_rejected(self):
        settings = self.load({"CHANNELS_JSON":
                              '{"text":{"base":"http://a/v1","capability":"text",'
                              '"headers":{"Authorization":"Bearer k"}}}'})
        self.assertEqual(settings.channels["text"].headers,
                         {"Authorization": "Bearer k"})
        with self.assertRaises(config.ConfigError) as caught:
            self.load({"CHANNELS_JSON":
                       '{"text":{"base":"http://a/v1","capability":"text",'
                       '"headers":{"Authorization": 42}}}'})
        self.assertTrue(any("string" in p for p in caught.exception.problems))

    def test_the_energy_class_follows_the_capability(self):
        settings = self.load({"CHANNELS_JSON":
                              '{"text":{"base":"http://a/v1","capability":"text"},'
                              '"vision":{"base":"http://c/v1","capability":"vision"},'
                              '"voice":{"base":"http://d","capability":"voice"},'
                              '"x":{"base":"http://e/v1","capability":"text"}}',
                              "MODEL_SMALL": "x:m", "MODEL_LARGE": "x:m",
                              "MODEL_VISION": "vision:vl", "MODEL_VOICE": "voice:chain"})
        classes = {c.name: c.energy_class for c in settings.channels.values()}
        self.assertEqual(classes, {"text": "burst", "vision": "forward",
                                   "voice": "continuous", "x": "burst"})

    def test_unified_multimodal_server_shares_one_base_across_text_and_vision(self):
        settings = self.load({
            "CHANNELS_JSON": '{"text":{"base":"http://127.0.0.1:8090/v1","capability":"text","draw_w":35.0},'
                             '"vision":{"base":"http://127.0.0.1:8090/v1","capability":"vision","draw_w":35.0}}',
            "MODEL_LARGE": "mlx-community/gemma-4-12B-it-4bit",
            "MODEL_VISION": "vision:mlx-community/gemma-4-12B-it-4bit",
        })
        self.assertEqual(settings.models["large"], "mlx-community/gemma-4-12B-it-4bit")
        self.assertEqual(settings.vision_model, "vision:mlx-community/gemma-4-12B-it-4bit")
        self.assertEqual(
            settings.route_for(settings.models["large"]),
            ("text", "mlx-community/gemma-4-12B-it-4bit"),
        )
        self.assertEqual(
            settings.route_for(settings.vision_model),
            ("vision", "mlx-community/gemma-4-12B-it-4bit"),
        )

    def test_channel_declarative_metadata_valid_partial_and_omitted(self):
        channels = {
            "text": {"base": "http://127.0.0.1:8090/v1", "capability": "text",
                     "family": "gemma", "accelerator": "apple", "size_class": "large"},
            "gpu-worker": {"base": "http://192.0.2.10:8080/v1", "capability": "text",
                           "family": "qwen3.5", "accelerator": "gpu", "size_class": "small"},
            "npu-worker": {"base": "http://192.0.2.11:8080/v1", "capability": "text",
                           "family": "bailing_v1-a", "accelerator": "npu", "size_class": "medium"},
            "cpu-worker": {"base": "http://192.0.2.12:8080/v1", "capability": "text",
                           "family": "lfm", "accelerator": "cpu"},
            "bare": {"base": "http://192.0.2.13:8080/v1", "capability": "text"},
        }
        settings = self.load({"CHANNELS_JSON": json.dumps(channels)})
        self.assertEqual(
            (settings.channels["text"].family,
             settings.channels["text"].accelerator,
             settings.channels["text"].size_class),
            ("gemma", "apple", "large"),
        )
        self.assertEqual(
            (settings.channels["gpu-worker"].family,
             settings.channels["gpu-worker"].accelerator,
             settings.channels["gpu-worker"].size_class),
            ("qwen3.5", "gpu", "small"),
        )
        self.assertEqual(
            (settings.channels["npu-worker"].family,
             settings.channels["npu-worker"].accelerator,
             settings.channels["npu-worker"].size_class),
            ("bailing_v1-a", "npu", "medium"),
        )
        self.assertEqual(
            (settings.channels["cpu-worker"].family,
             settings.channels["cpu-worker"].accelerator,
             settings.channels["cpu-worker"].size_class),
            ("lfm", "cpu", ""),
        )
        self.assertEqual(
            (settings.channels["bare"].family,
             settings.channels["bare"].accelerator,
             settings.channels["bare"].size_class),
            ("", "", ""),
        )

    def test_channel_declarative_metadata_rejects_empty_null_and_invalid_values(self):
        base_ch = {"base": "http://127.0.0.1:8090/v1", "capability": "text"}
        invalid_cases = [
            ("family", ""),
            ("family", "   "),
            ("family", " qwen"),
            ("family", "qwen "),
            ("family", "qwen\n"),
            ("family", "Qwen"),
            ("family", "GEMMA"),
            ("family", "qwen/3"),
            ("family", "qwen:4b"),
            ("family", "qw\u00e9n"),
            ("family", None),
            ("family", 123),
            ("family", True),
            ("family", ["qwen"]),
            ("accelerator", ""),
            ("accelerator", "   "),
            ("accelerator", " gpu"),
            ("accelerator", "GPU"),
            ("accelerator", "tpu"),
            ("accelerator", "metal"),
            ("accelerator", None),
            ("accelerator", 1),
            ("accelerator", False),
            ("accelerator", ["gpu"]),
            ("size_class", ""),
            ("size_class", "   "),
            ("size_class", " small"),
            ("size_class", "Large"),
            ("size_class", "xl"),
            ("size_class", "tiny"),
            ("size_class", None),
            ("size_class", 2),
            ("size_class", True),
            ("size_class", {}),
        ]
        for key, bad_value in invalid_cases:
            with self.subTest(key=key, value=bad_value):
                entry = dict(base_ch)
                entry[key] = bad_value
                with self.assertRaisesRegex(config.ConfigError, key):
                    self.load({"CHANNELS_JSON": json.dumps({"text": entry})})

    def test_burst_min_surplus_w_validated_in_policy_json(self):
        self.assertEqual(self.load({}).policy.burst_min_surplus_w, 500.0)
        for valid, expected in ((0, 0), (0.0, 0.0), (650, 650), (725.5, 725.5)):
            with self.subTest(valid=valid):
                settings = self.load({"POLICY_JSON": json.dumps({"burst_min_surplus_w": valid})})
                self.assertEqual(settings.policy.burst_min_surplus_w, expected)
        for raw_json in (
            '{"burst_min_surplus_w": -0.1}',
            '{"burst_min_surplus_w": -500}',
            '{"burst_min_surplus_w": null}',
            '{"burst_min_surplus_w": "500"}',
            '{"burst_min_surplus_w": true}',
            '{"burst_min_surplus_w": false}',
            '{"burst_min_surplus_w": NaN}',
            '{"burst_min_surplus_w": Infinity}',
            '{"burst_min_surplus_w": -Infinity}',
        ):
            with self.subTest(raw_json=raw_json):
                with self.assertRaisesRegex(config.ConfigError, "burst_min_surplus_w"):
                    self.load({"POLICY_JSON": raw_json})

    def test_green_grid_policy_fields_validated_in_policy_json(self):
        defaults = self.load({}).policy
        self.assertFalse(defaults.allow_green_grid)
        self.assertEqual(defaults.green_grid_min_renewable_pct, 75.0)
        self.assertEqual(defaults.green_grid_max_co2_g_kwh, 150.0)
        self.assertEqual(defaults.green_grid_max_price_eur_kwh, 0.05)
        self.assertIn("green grid      disabled", config.describe(self.load({})))

        enabled = self.load({
            "POLICY_JSON": json.dumps({
                "allow_green_grid": True,
                "green_grid_min_renewable_pct": 80.5,
                "green_grid_max_co2_g_kwh": 120,
                "green_grid_max_price_eur_kwh": -0.02,
            })
        })
        self.assertTrue(enabled.policy.allow_green_grid)
        self.assertEqual(enabled.policy.green_grid_min_renewable_pct, 80.5)
        self.assertEqual(enabled.policy.green_grid_max_co2_g_kwh, 120)
        self.assertEqual(enabled.policy.green_grid_max_price_eur_kwh, -0.02)
        self.assertIn("green grid      enabled", config.describe(enabled))

        for raw_json, key in (
            ('{"allow_green_grid": "true"}', "allow_green_grid"),
            ('{"allow_green_grid": 1}', "allow_green_grid"),
            ('{"green_grid_min_renewable_pct": -0.1}', "green_grid_min_renewable_pct"),
            ('{"green_grid_min_renewable_pct": 100.1}', "green_grid_min_renewable_pct"),
            ('{"green_grid_min_renewable_pct": NaN}', "green_grid_min_renewable_pct"),
            ('{"green_grid_min_renewable_pct": true}', "green_grid_min_renewable_pct"),
            ('{"green_grid_max_co2_g_kwh": -0.1}', "green_grid_max_co2_g_kwh"),
            ('{"green_grid_max_co2_g_kwh": Infinity}', "green_grid_max_co2_g_kwh"),
            ('{"green_grid_max_price_eur_kwh": NaN}', "green_grid_max_price_eur_kwh"),
            ('{"green_grid_max_price_eur_kwh": -Infinity}', "green_grid_max_price_eur_kwh"),
            ('{"green_grid_max_price_eur_kwh": "0.05"}', "green_grid_max_price_eur_kwh"),
            ('{"green_grid_unknown": 1}', "unknown policy keys"),
        ):
            with self.subTest(raw_json=raw_json):
                with self.assertRaisesRegex(config.ConfigError, key):
                    self.load({"POLICY_JSON": raw_json})
