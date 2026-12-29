"""One interactive turn's authority at the tool execution boundary."""

from __future__ import annotations

from dataclasses import dataclass

from .tool_catalog import ALLOWED_TOOLS, PRIVATE_RESULT_TOOLS, PUBLIC_TOOLS, TOOL_SPECS
from .ui_strings import model_text
from .work_checkpoint import prepare_step, remaining_steps


_PARAMETERS = {spec["name"]: spec["parameters"] for spec in TOOL_SPECS}
MAX_ARRAY_ITEMS = 64
MAX_SCHEMA_DEPTH = 2


def _validate_value(field: dict, value: object, *, depth: int = 0) -> bool:
    if not isinstance(field, dict) or depth > MAX_SCHEMA_DEPTH:
        return False
    ftype = field.get("type")
    if ftype == "string":
        valid = isinstance(value, str) and bool(value.strip())
    elif ftype == "integer":
        valid = (
            isinstance(value, int)
            and not isinstance(value, bool)
            and field.get("minimum", value) <= value <= field.get("maximum", value)
        )
    elif ftype == "boolean":
        valid = isinstance(value, bool)
    elif ftype == "array":
        if not isinstance(value, list):
            valid = False
        else:
            min_items = field.get("minItems", 0)
            max_items = field.get("maxItems", MAX_ARRAY_ITEMS)
            if not (
                isinstance(min_items, int)
                and not isinstance(min_items, bool)
                and isinstance(max_items, int)
                and not isinstance(max_items, bool)
                and 0 <= min_items <= max_items
            ):
                valid = False
            elif not (min_items <= len(value) <= max_items):
                valid = False
            elif "items" in field:
                item_schema = field["items"]
                valid = isinstance(item_schema, dict) and all(
                    _validate_value(item_schema, item, depth=depth + 1) for item in value
                )
            else:
                valid = True
    else:
        valid = False
    if not valid:
        return False
    if "enum" in field:
        return any(type(value) is type(opt) and value == opt for opt in field["enum"])
    return True


def _validate(name: str, arguments: dict) -> None:
    schema = _PARAMETERS[name]
    if not set(schema.get("required", ())) <= arguments.keys():
        raise ValueError(model_text("tool.invalid_arguments"))
    for key, value in arguments.items():
        field = schema["properties"].get(key)
        if not field:
            continue
        if not _validate_value(field, value):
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
