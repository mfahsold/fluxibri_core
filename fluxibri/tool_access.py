"""One interactive turn's authority at the tool execution boundary."""

from __future__ import annotations

from dataclasses import dataclass

from .tool_catalog import ALLOWED_TOOLS, PRIVATE_RESULT_TOOLS, PUBLIC_TOOLS, TOOL_SPECS
from .ui_strings import model_text
from .work_checkpoint import prepare_step, remaining_steps


_PARAMETERS = {spec["name"]: spec["parameters"] for spec in TOOL_SPECS}


def _validate(name: str, arguments: dict) -> None:
    schema = _PARAMETERS[name]
    required = set(schema.get("required", ()))
    if not required <= arguments.keys():
        raise ValueError(model_text("tool.invalid_arguments"))
    for key, value in arguments.items():
        field = schema["properties"].get(key)
        if not field:
            continue
        if value is None and key not in required:
            continue
        if field["type"] == "string":
            valid = isinstance(value, str) and (
                bool(value.strip()) or (key not in required and "enum" not in field)
            )
        elif field["type"] == "integer":
            valid = type(value) is int and field.get("minimum", value) <= value <= field.get("maximum", value)
        elif field["type"] == "boolean":
            valid = type(value) is bool
        else:
            valid = False
        if not valid or ("enum" in field and value not in field["enum"]):
            raise ValueError(model_text("tool.invalid_arguments"))


@dataclass
class ToolAccess:
    available: frozenset[str]
    granted: frozenset[str]
    private_context: bool = False
    closed: bool = False

    def allowed(self, *, next_tool="", offered=None) -> frozenset[str]:
        if self.closed:
            return frozenset()
        allowed = ALLOWED_TOOLS & self.available & self.granted
        if self.private_context:
            allowed -= PUBLIC_TOOLS
        if offered is not None:
            allowed &= offered
        return allowed & {next_tool} if next_tool else allowed

    def prepare(self, name, arguments, *, next_tool="", offered=None, work=None,
                durable=False, bindings=None) -> dict:
        """Authorize, bind owner-controlled arguments, and validate before any effect.

        The caller holds its turn lock through execution and receipt handling.
        Mark private reads before dispatch, including reads that return errors.
        """
        if not isinstance(name, str) or name not in self.allowed():
            raise ValueError(model_text("voice.tool_unavailable"))
        if work is not None:
            pending = remaining_steps(work)
            if not pending:
                raise ValueError(model_text("voice.tool_unavailable"))
            next_tool = pending[0]
        if next_tool and name != next_tool:
            raise ValueError(model_text("ask.tool_step_required", tool=next_tool))
        if offered is not None and name not in offered:
            raise ValueError(model_text("voice.tool_unavailable"))
        if not isinstance(arguments, dict):
            raise ValueError(model_text("tool.invalid_arguments"))
        args = {**arguments, **bindings} if bindings else arguments
        if work is not None:
            try:
                args = prepare_step(work, name, args, durable=durable)
            except ValueError as error:
                from .i18n import wrap_tool_error
                raise ValueError(wrap_tool_error(error)) from error
        _validate(name, args)
        if name in PRIVATE_RESULT_TOOLS:
            self.private_context = True
        return args
