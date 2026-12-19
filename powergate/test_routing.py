#!/usr/bin/env python3
"""Pure selection tests: no HTTP server, no subprocess, no sleeps.

Every branch of select_route is a case here; the HTTP suite then only has to
prove that the handler applies the result faithfully.
"""

import json
import unittest

import config
import routing
from policy import Signals

CHANNELS = {
    "text": {"base": "http://127.0.0.1:8090/v1", "capability": "text",
             "draw_w": 35.0},
    "vision": {"base": "http://127.0.0.1:8090/v1", "capability": "vision",
               "draw_w": 35.0},
    "small": {"base": "http://127.0.0.1:8080/v1", "capability": "text",
              "models": ["tiny"], "draw_w": 15.0},
    "dear": {"base": "http://127.0.0.1:8087/v1", "capability": "text",
             "models": ["big"], "draw_w": 40.0},
    "voice": {"base": "http://127.0.0.1:8085", "capability": "voice"},
    "dust": {"base": "http://127.0.0.1:8096/v1", "capability": "model3d",
             "models": ["dust-9b"], "draw_w": 35.0, "max_inflight": 1},
}

SUNNY = Signals(pv_w=1000.0, load_w=100.0, battery_soc=50.0)
DARK = Signals(pv_w=0.0, load_w=120.0, battery_soc=10.0)


def settings(**env):
    values = {
        "POWERGATE_MODE": "on",
        "ENERGY_ENDPOINT": "http://127.0.0.1:9100/energy",
        "MODEL_SMALL": "small:tiny",
        "MODEL_LARGE": "mlx-community/gemma-4-12B-it-4bit",
        "MODEL_VISION": "vision:vl",
        "MODEL_VOICE": "voice:chain",
        "CHANNELS_JSON": json.dumps(CHANNELS),
    }
    values.update(env)
    return config.load(values)


def image_request(model=""):
    return {"model": model, "messages": [{"role": "user", "content": [
        {"type": "text", "text": "was ist das?"},
        {"type": "image_url", "image_url": {"url": "data:image/png;base64,AAAA"}}]}]}


class SelectRouteTest(unittest.TestCase):
    def route(self, payload, metered=True, signals=SUNNY, stale=False,
              job_class="interactive", required_tier="", task=None,
              path=routing.CHAT_COMPLETIONS_PATH, **env):
        return routing.select_route(
            payload=payload, job_class=job_class, metered=metered,
            settings=settings(**env), signals=signals, stale=stale,
            error="stale plant" if stale else "",
            required_tier=required_tier, task=task, path=path)

    def test_model3d_text_and_photo_use_the_background_floor_and_own_completion_ceiling(self):
        requests = ({"model": "dust:dust-9b"}, image_request("dust:dust-9b"))
        for request in requests:
            with self.subTest(request=request):
                options = {"job_class": "background", "task": "model3d",
                           "path": "/v1/chat/completions", "required_tier": "large"}
                affordable = self.route(request, signals=Signals(pv_w=1200), **options)
                self.assertEqual((affordable.status, affordable.channel.name, affordable.served_model),
                                 (200, "dust", "dust-9b"))
                self.assertEqual(affordable.decision.max_tokens, 4096)
                self.assertEqual(affordable.upstream_payload(dict(request, max_tokens=1600))["max_tokens"],
                                 1600)
                self.assertEqual(affordable.upstream_payload(dict(request, max_tokens=5000))["max_tokens"],
                                 4096)
                self.assertEqual(routing.pool_routes(affordable, request, settings()), [affordable])
                for denied in (self.route(request, signals=SUNNY, **options),
                               self.route(request, signals=Signals(pv_w=1200), stale=True, **options)):
                    self.assertEqual(denied.status, 503)
                    self.assertTrue(denied.refused)
                    self.assertIsNone(denied.channel)
        regular = self.route({"model": "agent"}, job_class="background", signals=Signals(pv_w=1200))
        self.assertEqual(regular.decision.max_tokens, settings().policy.batch_max_tokens)

    def test_model3d_requires_an_advertised_named_route(self):
        for name in ("missing:dust-9b", "dust:other", "text:some-model"):
            with self.subTest(name=name):
                result = self.route({"model": name}, job_class="background", task="model3d",
                                    path="/v1/chat/completions")
                self.assertEqual((result.status, result.error_type), (503, "model3d_unavailable"))
                self.assertEqual(result.retry_after_s, 900)
                self.assertIsNone(result.channel)

    def test_model3d_aliases_are_rejected_by_ordinary_chat(self):
        for name in ("dust:dust-9b", "dust-9b"):
            for metered in (True, False):
                with self.subTest(name=name, metered=metered):
                    result = self.route(image_request(name), metered=metered)
                    self.assertEqual(result.status, 400)
                    self.assertIsNone(result.channel)

    def test_text_request_picks_the_granted_tier(self):
        route = self.route({"model": ""})
        self.assertEqual(route.status, 200)
        self.assertEqual(route.capability, "text")
        self.assertEqual(route.decision.tier, "large")
        self.assertEqual(route.served_model,
                         "mlx-community/gemma-4-12B-it-4bit")
        self.assertEqual(route.channel.name, "text")

    def test_text_only_pool_peer_receives_plain_chat_but_no_tool_protocol(self):
        channels = {**CHANNELS, "small": dict(CHANNELS["small"], max_inflight=1)}
        env = {"CHANNELS_JSON": json.dumps(channels)}
        configured = settings(
            **env, MODEL_POOLS_JSON='{"large":[{"model":"small:tiny","text_only":true}]}')
        legacy = settings(**env, MODEL_POOLS_JSON='{"large":[{"model":"small:tiny"}]}')
        user = {"role": "user", "content": "Hello"}
        request = {"model": "agent", "messages": [user]}
        route = self.route(request, **env)
        self.assertEqual([item.channel.name for item in routing.pool_routes(route, request, configured)],
                         ["text", "small"])
        text_part = {"role": "user", "content": [{"type": "text", "text": "Hi"}]}
        self.assertEqual(routing.eligible_peers(configured, "large", {"messages": [text_part]})[0].model,
                         "small:tiny")

        call = {"name": "lookup", "arguments": "{}"}
        requests_with_tools = (
            dict(request, tools=[{"type": "function", "function": {"name": "lookup"}}]),
            dict(request, tool_choice="none"),
            dict(request, parallel_tool_calls=False),
            dict(request, functions=[{"name": "lookup"}]),
            dict(request, function_call="auto"),
            dict(request, messages=[user, {"role": "assistant", "content": None,
                                          "tool_calls": [{"id": "one", "type": "function",
                                                          "function": call}]}]),
            dict(request, messages=[user, {"role": "assistant", "content": "",
                                          "function_call": call}]),
            dict(request, messages=[{"role": "tool", "content": "Result"}]),
            dict(request, messages=[{"role": "function", "content": "Result"}]),
            dict(request, messages=[dict(user, tool_call_id="one")]),
        )
        for with_tools in requests_with_tools:
            with self.subTest(payload=with_tools):
                self.assertEqual(routing.pool_routes(route, with_tools, configured), [route])
                self.assertTrue(routing.eligible_peers(legacy, "large", with_tools))
        for non_chat in ({"messages": None}, {"messages": []}, image_request("agent")):
            with self.subTest(payload=non_chat):
                self.assertFalse(routing.eligible_peers(configured, "large", non_chat))

    def test_plain_text_restriction_applies_to_pinning_and_bypass(self):
        plain = {"messages": [{"role": "user", "content": "Hi"}]}
        for channel_flag in (False, True):
            channels = {**CHANNELS, "small": dict(CHANNELS["small"], max_inflight=1,
                                                 text_only=channel_flag)}
            env = {"CHANNELS_JSON": json.dumps(channels), "MODEL_POOLS_JSON": json.dumps({
                "large": [{"model": "small:tiny", "text_only": not channel_flag}],
            })}
            for name in ("tiny", "small:tiny", "fluxibri-small"):
                for metered in (True, False):
                    with self.subTest(channel_flag=channel_flag, name=name, metered=metered):
                        allowed = self.route(dict(plain, model=name), metered=metered, **env)
                        self.assertEqual((allowed.status, allowed.channel.name), (200, "small"))
                        for payload in (dict(plain, tool_choice="none"),
                                        dict(plain, modalities=["text", "audio"]),
                                        {"messages": [{"role": "tool", "content": "result"}]}):
                            rejected = self.route(dict(payload, model=name), metered=metered, **env)
                            self.assertEqual((rejected.status, rejected.error_type),
                                             (400, "unsupported_capability"))
                            self.assertIsNone(rejected.channel)

    def test_a_cheaper_named_model_is_kept(self):
        route = self.route({"model": "tiny"})
        self.assertEqual(route.decision.model, "tiny")
        self.assertEqual(route.channel.name, "small")
        self.assertEqual(route.named_note, "named model kept")

    def test_a_dearer_named_model_is_not_run(self):
        route = self.route({"model": "big"},
                           signals=Signals(pv_w=300.0, load_w=100.0,
                                           battery_soc=50.0))
        self.assertEqual(route.decision.tier, "small")
        self.assertEqual(route.decision.model, "tiny")
        self.assertEqual(route.channel.name, "small")
        self.assertEqual(route.named_note,
                         "named channel above the granted watts")

    def test_vision_is_chosen_by_content(self):
        route = self.route(image_request())
        self.assertEqual(route.capability, "vision")
        self.assertEqual(route.decision.tier, "vision")
        self.assertEqual(route.channel.name, "vision")
        self.assertEqual(route.served_model, "vl")

    def test_development_mode_still_routes_images_by_capability(self):
        for requested, expected in (("", "vl"), ("tiny", "vl"), ("vision:other-model", "other-model")):
            with self.subTest(requested=requested):
                route = self.route(image_request(requested), metered=False)
                self.assertEqual(route.channel.name, "vision")
                self.assertEqual(route.served_model, expected)

    def test_vision_without_a_channel_fails_closed(self):
        for metered in (True, False):
            with self.subTest(metered=metered):
                route = self.route(image_request(), metered=metered, MODEL_VISION="", MODEL_VOICE="",
                                   MODEL_SMALL="text:tiny", CHANNELS_JSON=json.dumps({
                    "text": {"base": "http://127.0.0.1:8090/v1", "capability": "text"}}))
                self.assertEqual(route.status, 503)
                self.assertEqual(route.error_type, "power_budget")
                self.assertEqual(route.retry_after_s, 3600)

    def test_image_model_finds_its_channel_by_name(self):
        # PxlTshirt asks for image:pixelart while the pixelart worker lives on
        # its own image channel. The capability stays image; the model name
        # decides which worker serves it.
        channels = dict(CHANNELS, **{
            "image": {"base": "http://127.0.0.1:8094/v1", "capability": "image",
                      "models": ["flux2-klein-4b"], "draw_w": 50.0, "max_inflight": 1},
            "pixelart": {"base": "http://127.0.0.1:8096/v1", "capability": "image",
                         "models": ["pixelart"], "draw_w": 50.0, "max_inflight": 1},
        })
        for requested, channel, model in (
                ("image:pixelart", "pixelart", "pixelart"),
                ("image:flux2-klein-4b", "image", "flux2-klein-4b"),
                ("pixelart:pixelart", "pixelart", "pixelart")):
            with self.subTest(requested=requested):
                route = self.route({"model": requested}, metered=False,
                                   CHANNELS_JSON=json.dumps(channels),
                                   MODEL_SMALL="small:tiny", MODEL_VISION="vision:vl",
                                   MODEL_VOICE="voice:chain",
                                   path="/v1/images/generations")
                self.assertEqual((route.status, route.channel.name, route.served_model),
                                 (200, channel, model))
        unknown = self.route({"model": "image:unknown"}, metered=False,
                             CHANNELS_JSON=json.dumps(channels),
                             MODEL_SMALL="small:tiny", MODEL_VISION="vision:vl",
                             MODEL_VOICE="voice:chain",
                             path="/v1/images/generations")
        self.assertEqual((unknown.status, unknown.error_type), (400, "bad_request"))

    def test_any_image_path_routes_as_image_capability(self):
        # New image operations (sprite-sheet, upscale, ...) must route through
        # the same image capability without a gate code change.
        channels = dict(CHANNELS, **{
            "pixelart": {"base": "http://127.0.0.1:8096/v1", "capability": "image",
                         "models": ["pixelart"], "draw_w": 50.0, "max_inflight": 1},
        })
        route = self.route({"model": "pixelart"}, metered=False,
                           CHANNELS_JSON=json.dumps(channels),
                           MODEL_SMALL="small:tiny", MODEL_VISION="vision:vl",
                           MODEL_VOICE="voice:chain",
                           path="/v1/images/sprite-sheet")
        self.assertEqual(route.status, 200)
        self.assertEqual(route.capability, "image")
        self.assertEqual(route.channel.name, "pixelart")

    def test_the_voice_model_name_is_a_session_not_a_request(self):
        route = self.route({"model": "chain"})
        self.assertEqual(route.status, 400)
        self.assertEqual(route.error_type, "session")
        self.assertIn("/v1/session", route.error_message)

    def test_a_dark_plant_refuses_with_the_verdict_and_retry(self):
        route = self.route({"model": "x"}, signals=DARK)
        self.assertEqual(route.status, 503)
        self.assertTrue(route.refused)
        self.assertFalse(route.decision.allowed)
        self.assertEqual(route.retry_after_s, 300)
        self.assertIn("no production", route.decision.reason)

    def test_stale_is_a_refusal_with_its_own_reason(self):
        route = self.route({"model": "x"}, stale=True)
        self.assertTrue(route.refused)
        self.assertTrue(route.stale)
        self.assertFalse(route.decision.allowed)
        self.assertEqual((route.decision.tier, route.decision.max_tokens), ("idle", 0))
        self.assertEqual(route.decision.retry_after_s, route.retry_after_s)
        self.assertEqual(route.log_fields()["reason"], "stale power signal")

    def test_bypass_moves_the_named_model_verbatim(self):
        route = self.route({"model": "big"}, metered=False)
        self.assertIsNone(route.decision)
        self.assertEqual(route.channel.name, "dear")
        self.assertEqual(route.served_model, "big")
        self.assertEqual(route.log_fields()["reason"], "gating bypassed")

    def test_bypass_resolves_the_internal_text_alias(self):
        for tier, channel, model in (("small", "small", "tiny"),
                                     ("large", "text", "mlx-community/gemma-4-12B-it-4bit")):
            with self.subTest(tier=tier):
                result = self.route({"model": routing.SMALL_ROUTE}, metered=False,
                                    required_tier=tier)
                self.assertIsNone(result.decision)
                self.assertEqual(result.channel.name, channel)
                self.assertEqual(result.served_model, model)

    def test_background_waits_for_the_batch_bar(self):
        route = self.route({"model": "x"}, job_class="background",
                           signals=Signals(pv_w=700.0, load_w=100.0,
                                           battery_soc=50.0))
        self.assertTrue(route.refused)
        self.assertEqual(route.retry_after_s, 900)
        self.assertIn("batch surplus", route.decision.reason)

    def test_a_required_tier_is_a_floor_not_a_wish(self):
        route = self.route({"model": "tiny"},
                           signals=Signals(pv_w=300.0, load_w=100.0,
                                           battery_soc=50.0),
                           required_tier="large")
        self.assertEqual(route.status, 503)
        self.assertEqual(route.error_type, "power_budget")
        self.assertEqual(route.required_tier, "large")
        self.assertIn("required tier large", route.error_message)
        self.assertGreater(route.retry_after_s, 0)
        self.assertIsNone(route.channel)

    def test_floor_uses_the_configured_interactive_retry(self):
        route = self.route({}, signals=Signals(pv_w=300, load_w=100),
                           required_tier="large", POLICY_JSON='{"interactive_retry_after_s":71}')
        self.assertEqual((route.status, route.retry_after_s), (503, 71))

    def test_the_energy_verdict_is_answered_before_the_floor(self):
        route = self.route({"model": "x"}, signals=DARK,
                           required_tier="large")
        self.assertTrue(route.refused)
        self.assertIn("no production", route.log_fields()["reason"])

    def test_a_required_tier_that_is_paid_is_served_and_logged(self):
        route = self.route({"model": "x"}, required_tier="large")
        self.assertEqual(route.status, 200)
        self.assertEqual(route.log_fields()["required"], "large")

    def test_large_floor_cannot_be_met_by_the_named_small_model(self):
        route = self.route({"model": "tiny"}, required_tier="large")
        self.assertEqual(route.status, 200)
        self.assertEqual(route.channel.name, "text")
        self.assertEqual(route.named_note, "named model does not meet the large tier")

    def test_large_floor_accepts_a_qualified_pinned_peer(self):
        channels = dict(CHANNELS, dear=dict(CHANNELS["dear"], draw_w=30, max_inflight=1))
        route = self.route({"model": "dear:big"}, required_tier="large",
                           CHANNELS_JSON=json.dumps(channels),
                           MODEL_POOLS_JSON='{"large":[{"model":"dear:big"}]}')
        self.assertEqual(route.status, 200)
        self.assertEqual(route.channel.name, "dear")
        self.assertEqual(route.pool, "")

    def test_small_alias_keeps_the_small_budget_during_large_surplus(self):
        route = self.route({"model": routing.SMALL_ROUTE}, required_tier="small")
        self.assertEqual(route.decision.tier, "large")
        self.assertEqual(route.served_model, "tiny")
        self.assertEqual(route.decision.max_tokens, settings().policy.small_max_tokens)
        refused = self.route({"model": routing.SMALL_ROUTE}, signals=DARK)
        self.assertEqual(refused.status, 503)

    def test_an_unknown_required_tier_is_a_client_error(self):
        route = self.route({"model": "x"}, required_tier="riesig")
        self.assertEqual(route.status, 400)
        self.assertIn("small or large", route.error_message)

    def test_required_tier_does_not_block_a_bypass(self):
        route = self.route({"model": "big"}, metered=False,
                           required_tier="large")
        self.assertEqual(route.status, 200)

    def test_log_fields_are_derived_from_the_route(self):
        fields = self.route({"model": "tiny"}).log_fields()
        self.assertEqual(fields["capability"], "text")
        self.assertEqual(fields["channel"], "small")
        self.assertEqual(fields["model"], "tiny")
        self.assertEqual(fields["allowed"], True)
        self.assertEqual(fields["named"], "named model kept")


if __name__ == "__main__":
    unittest.main()
