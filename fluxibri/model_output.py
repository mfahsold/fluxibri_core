"""Distinguish assistant prose from leaked model tool protocol."""

import re


# Kept compatible with JavaScript so Pi can also exclude rejected assistant
# messages from continuation context.
TOOL_PROTOCOL_PATTERN = (
    r"<\s*/?\s*(?:tool_call(?:s)?|\|tool_call(?:s)?(?:_(?:start|end))?\|?)"
    r"(?=[\s>]|$)|<\s*(?:function|parameter)\s*="
)
_TOOL_PROTOCOL = re.compile(TOOL_PROTOCOL_PATTERN, re.IGNORECASE)


def has_tool_protocol(text: str) -> bool:
    return bool(_TOOL_PROTOCOL.search(text))
