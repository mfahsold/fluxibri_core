//! Small Markdown reader for native answer bubbles.
//!
//! The model returns Markdown (headings, emphasis, lists, fenced code,
//! tables) plus inline and display LaTeX. The app renders it with AppKit
//! attributed strings; this module owns the syntax so the view code only
//! maps spans and block kinds to fonts, colours and paragraph styles.

use crate::latex;

#[derive(Clone, Debug, Default, PartialEq, Eq)]
pub struct InlineStyle {
    pub bold: bool,
    pub italic: bool,
    pub code: bool,
    pub strike: bool,
    pub link: bool,
    pub math: bool,
    pub secondary: bool,
    pub accent: bool,
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub enum BlockKind {
    Paragraph,
    Heading(u8),
    List {
        depth: usize,
        ordered: bool,
        marker_chars: usize,
    },
    Quote,
    Code,
    Rule,
    Table,
    DisplayMath,
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct Span {
    pub text: String,
    pub style: InlineStyle,
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct Block {
    pub kind: BlockKind,
    pub spans: Vec<Span>,
}

pub fn parse(input: &str) -> Vec<Block> {
    let normalized = input.replace("\r\n", "\n").replace('\r', "\n");
    let lines: Vec<&str> = normalized.split('\n').collect();
    let mut blocks: Vec<Block> = Vec::new();
    let mut i = 0usize;
    let mut paragraph_open = false;
    let mut last_hard_break = false;
    let mut last_was_list = false;

    while i < lines.len() {
        let raw = lines[i];
        let trimmed = raw.trim();
        if trimmed.is_empty() {
            paragraph_open = false;
            last_was_list = false;
            i += 1;
            continue;
        }
        let leading_content = raw.trim_start_matches([' ', '\t']);
        let leading = raw.len().saturating_sub(leading_content.len());

        if let Some((fence_char, fence_len)) = fence_start(leading_content) {
            let mut code_lines: Vec<&str> = Vec::new();
            i += 1;
            while i < lines.len() {
                let candidate = lines[i].trim_start();
                if fence_close(candidate, fence_char, fence_len) {
                    i += 1;
                    break;
                }
                code_lines.push(lines[i]);
                i += 1;
            }
            if code_lines.is_empty() {
                code_lines.push("");
            }
            for line in code_lines {
                let style = InlineStyle {
                    code: true,
                    ..InlineStyle::default()
                };
                let mut spans = Vec::new();
                push_span(&mut spans, line, &style);
                blocks.push(Block {
                    kind: BlockKind::Code,
                    spans,
                });
            }
            paragraph_open = false;
            last_was_list = false;
            continue;
        }

        if let Some((rendered, consumed)) = display_math_block(&lines, i, trimmed, "$$", "$$") {
            let style = InlineStyle {
                math: true,
                ..InlineStyle::default()
            };
            let mut spans = Vec::new();
            push_span(&mut spans, &rendered, &style);
            blocks.push(Block {
                kind: BlockKind::DisplayMath,
                spans,
            });
            i += consumed;
            paragraph_open = false;
            last_was_list = false;
            continue;
        }
        if let Some((rendered, consumed)) = display_math_block(&lines, i, trimmed, "\\[", "\\]") {
            let style = InlineStyle {
                math: true,
                ..InlineStyle::default()
            };
            let mut spans = Vec::new();
            push_span(&mut spans, &rendered, &style);
            blocks.push(Block {
                kind: BlockKind::DisplayMath,
                spans,
            });
            i += consumed;
            paragraph_open = false;
            last_was_list = false;
            continue;
        }

        if let Some((level, content)) = heading(trimmed) {
            let mut spans = Vec::new();
            parse_inline_into(content, InlineStyle::default(), &mut spans);
            blocks.push(Block {
                kind: BlockKind::Heading(level),
                spans,
            });
            i += 1;
            paragraph_open = false;
            last_was_list = false;
            continue;
        }

        if is_rule(trimmed) {
            let style = InlineStyle {
                accent: true,
                ..InlineStyle::default()
            };
            let mut spans = Vec::new();
            push_span(&mut spans, "────────────────────", &style);
            blocks.push(Block {
                kind: BlockKind::Rule,
                spans,
            });
            i += 1;
            paragraph_open = false;
            last_was_list = false;
            continue;
        }

        if let Some(content) = leading_content.strip_prefix('>') {
            let content = content.strip_prefix(' ').unwrap_or(content);
            let bar_style = InlineStyle {
                accent: true,
                ..InlineStyle::default()
            };
            let style = InlineStyle {
                secondary: true,
                ..InlineStyle::default()
            };
            let mut spans = Vec::new();
            push_span(&mut spans, "▍\t", &bar_style);
            parse_inline_into(content.trim_end(), style, &mut spans);
            blocks.push(Block {
                kind: BlockKind::Quote,
                spans,
            });
            i += 1;
            paragraph_open = false;
            last_was_list = false;
            continue;
        }

        if let Some(marker) = list_marker(leading_content) {
            let depth = (leading / 2).min(4);
            let marker_text = if marker.ordered {
                format!("{}.\t", marker.ordinal)
            } else {
                "•\t".to_string()
            };
            let marker_chars = marker_text.chars().count();
            let mut spans = Vec::new();
            let marker_style = InlineStyle {
                accent: true,
                ..InlineStyle::default()
            };
            let base = InlineStyle::default();
            push_span(&mut spans, &marker_text, &marker_style);
            parse_inline_into(
                &leading_content[marker.content_start..],
                base,
                &mut spans,
            );
            blocks.push(Block {
                kind: BlockKind::List {
                    depth,
                    ordered: marker.ordered,
                    marker_chars,
                },
                spans,
            });
            i += 1;
            paragraph_open = false;
            last_was_list = true;
            continue;
        }

        if last_was_list
            && leading >= 2
            && let Some(block) = blocks.last_mut()
        {
            let base = InlineStyle::default();
            push_span(&mut block.spans, " ", &base);
            parse_inline_into(leading_content.trim_end(), base, &mut block.spans);
            i += 1;
            continue;
        }

        if trimmed.starts_with('|') && i + 1 < lines.len() && is_table_separator(lines[i + 1]) {
            while i < lines.len() {
                let candidate = lines[i].trim();
                if !candidate.starts_with('|') {
                    break;
                }
                if is_table_separator(candidate) {
                    i += 1;
                    continue;
                }
                let inner = candidate.trim_matches('|');
                let row = inner
                    .split('|')
                    .map(str::trim)
                    .collect::<Vec<_>>()
                    .join(" │ ");
                let mut spans = Vec::new();
                parse_inline_into(&row, InlineStyle::default(), &mut spans);
                blocks.push(Block {
                    kind: BlockKind::Table,
                    spans,
                });
                i += 1;
            }
            paragraph_open = false;
            last_was_list = false;
            continue;
        }

        let hard_break = raw.ends_with("  ") || raw.trim_end().ends_with('\\');
        let mut content = leading_content.trim_end();
        if content.ends_with('\\') && !content.ends_with("\\\\") {
            content = content[..content.len() - 1].trim_end();
        }
        let base = InlineStyle::default();
        if paragraph_open
            && matches!(blocks.last().map(|block| &block.kind), Some(BlockKind::Paragraph))
        {
            if let Some(last) = blocks.last_mut() {
                if last_hard_break {
                    push_span(&mut last.spans, "\n", &base);
                } else {
                    push_span(&mut last.spans, " ", &base);
                }
                parse_inline_into(content, base, &mut last.spans);
            }
        } else {
            let mut spans = Vec::new();
            parse_inline_into(content, base, &mut spans);
            blocks.push(Block {
                kind: BlockKind::Paragraph,
                spans,
            });
        }
        paragraph_open = true;
        last_hard_break = hard_break;
        last_was_list = false;
        i += 1;
    }
    blocks
}

fn display_math_block(
    lines: &[&str],
    index: usize,
    trimmed: &str,
    open: &str,
    close: &str,
) -> Option<(String, usize)> {
    if !trimmed.starts_with(open) {
        return None;
    }
    let first = &trimmed[open.len()..];
    let mut content = String::new();
    if let Some(end) = find_unescaped(first, close) {
        content.push_str(&first[..end]);
        return Some((latex::render(content.trim()), 1));
    }
    content.push_str(first);
    let mut cursor = index + 1;
    while cursor < lines.len() {
        let line = lines[cursor];
        if let Some(end) = find_unescaped(line, close) {
            content.push('\n');
            content.push_str(&line[..end]);
            cursor += 1;
            return Some((latex::render(content.trim()), cursor - index));
        }
        content.push('\n');
        content.push_str(line);
        cursor += 1;
    }
    None
}

fn fence_start(content: &str) -> Option<(char, usize)> {
    let character = content.chars().next()?;
    if character != '`' && character != '~' {
        return None;
    }
    let count = content.chars().take_while(|value| *value == character).count();
    (count >= 3).then_some((character, count))
}

fn fence_close(content: &str, character: char, length: usize) -> bool {
    let count = content
        .chars()
        .take_while(|value| *value == character)
        .count();
    count >= length
}

fn heading(trimmed: &str) -> Option<(u8, &str)> {
    let count = trimmed.chars().take_while(|value| *value == '#').count();
    if count == 0 || count > 6 {
        return None;
    }
    let rest = &trimmed[count..];
    if !rest.starts_with([' ', '\t']) {
        return None;
    }
    let mut content = rest.trim();
    if let Some(stripped) = content.strip_suffix('#') {
        let trimmed_hashes = stripped.trim_end();
        if trimmed_hashes.len() < stripped.len() {
            content = trimmed_hashes;
        } else if stripped.is_empty() || stripped.ends_with(' ') {
            content = stripped.trim_end();
        }
    }
    Some((count as u8, content))
}

fn is_rule(trimmed: &str) -> bool {
    let compact: String = trimmed.chars().filter(|character| !character.is_whitespace()).collect();
    if compact.len() < 3 {
        return false;
    }
    let first = compact.chars().next().unwrap();
    matches!(first, '-' | '*' | '_') && compact.chars().all(|character| character == first)
}

fn is_table_separator(line: &str) -> bool {
    let candidate = line.trim();
    if !candidate.starts_with('|') || !candidate.ends_with('|') {
        return false;
    }
    let inner = candidate.trim_matches('|');
    let cells: Vec<&str> = inner.split('|').map(str::trim).collect();
    !cells.is_empty()
        && cells.iter().all(|cell| {
            let trimmed = cell.trim_matches(':');
            trimmed.len() >= 3 && trimmed.chars().all(|character| character == '-')
        })
}

struct ListMarker {
    ordered: bool,
    ordinal: String,
    content_start: usize,
}

fn list_marker(content: &str) -> Option<ListMarker> {
    let bytes = content.as_bytes();
    if bytes.is_empty() {
        return None;
    }
    if matches!(bytes[0], b'-' | b'*' | b'+') {
        if bytes.len() == 1 || bytes[1].is_ascii_whitespace() {
            let start = if bytes.len() == 1 { 1 } else { 2 };
            return Some(ListMarker {
                ordered: false,
                ordinal: String::new(),
                content_start: start,
            });
        }
        return None;
    }
    let digits = content
        .chars()
        .take_while(|character| character.is_ascii_digit())
        .count();
    if digits == 0 || digits > 9 {
        return None;
    }
    let delimiter = content.as_bytes().get(digits).copied()?;
    if delimiter != b'.' && delimiter != b')' {
        return None;
    }
    if content.len() > digits + 1 && !content.as_bytes()[digits + 1].is_ascii_whitespace() {
        return None;
    }
    let start = if content.len() == digits + 1 {
        digits + 1
    } else {
        digits + 2
    };
    Some(ListMarker {
        ordered: true,
        ordinal: content[..digits].to_string(),
        content_start: start,
    })
}

fn push_span(spans: &mut Vec<Span>, text: &str, style: &InlineStyle) {
    if text.is_empty() {
        return;
    }
    if let Some(last) = spans.last_mut()
        && &last.style == style
    {
        last.text.push_str(text);
        return;
    }
    spans.push(Span {
        text: text.to_owned(),
        style: style.clone(),
    });
}

fn flush(buffer: &mut String, style: &InlineStyle, spans: &mut Vec<Span>) {
    if !buffer.is_empty() {
        push_span(spans, buffer, style);
        buffer.clear();
    }
}

fn parse_inline_into(input: &str, style: InlineStyle, spans: &mut Vec<Span>) {
    let mut buffer = String::new();
    let mut index = 0usize;
    while index < input.len() {
        let rest = &input[index..];
        let Some(character) = rest.chars().next() else {
            break;
        };

        if character == '\\' {
            if let Some(after_open) = rest.strip_prefix("\\(")
                && let Some(end) = find_unescaped(after_open, "\\)")
            {
                let inner = &after_open[..end];
                flush(&mut buffer, &style, spans);
                let mut math_style = style.clone();
                math_style.math = true;
                math_style.code = false;
                push_span(spans, &latex::render(inner), &math_style);
                index += 2 + end + 2;
                continue;
            }
            if let Some(after_open) = rest.strip_prefix("\\[")
                && let Some(end) = find_unescaped(after_open, "\\]")
            {
                let inner = &after_open[..end];
                flush(&mut buffer, &style, spans);
                let mut math_style = style.clone();
                math_style.math = true;
                math_style.code = false;
                push_span(spans, &latex::render(inner), &math_style);
                index += 2 + end + 2;
                continue;
            }
            if let Some(next) = rest[1..].chars().next()
                && matches!(
                    next,
                    '\\' | '`' | '*' | '_' | '{' | '}' | '[' | ']' | '(' | ')' | '#' | '+'
                        | '-' | '.' | '!' | '$' | '~' | '|' | '>'
                )
            {
                buffer.push(next);
                index += 1 + next.len_utf8();
                continue;
            }
            buffer.push('\\');
            index += 1;
            continue;
        }

        if let Some(after_open) = rest.strip_prefix("$$") {
            if let Some(end) = find_unescaped(after_open, "$$") {
                let inner = &after_open[..end];
                if !inner.trim().is_empty() {
                    flush(&mut buffer, &style, spans);
                    let mut math_style = style.clone();
                    math_style.math = true;
                    math_style.code = false;
                    push_span(spans, &latex::render(inner), &math_style);
                    index += 2 + end + 2;
                    continue;
                }
            }
            buffer.push('$');
            index += 1;
            continue;
        }

        if character == '$' {
            if let Some(end) = find_math_close(&rest[1..]) {
                let inner = &rest[1..1 + end];
                if !inner.trim().is_empty() {
                    flush(&mut buffer, &style, spans);
                    let mut math_style = style.clone();
                    math_style.math = true;
                    math_style.code = false;
                    push_span(spans, &latex::render(inner), &math_style);
                    index += 1 + end + 1;
                    continue;
                }
            }
            buffer.push('$');
            index += 1;
            continue;
        }

        if character == '`' {
            let count = rest.chars().take_while(|value| *value == '`').count();
            let delimiter = "`".repeat(count);
            if let Some(end) = find_unescaped(&rest[count..], &delimiter) {
                let inner = &rest[count..count + end];
                let inner = if inner.len() >= 2
                    && inner.starts_with(' ')
                    && inner.ends_with(' ')
                {
                    &inner[1..inner.len() - 1]
                } else {
                    inner
                };
                flush(&mut buffer, &style, spans);
                let mut code_style = style.clone();
                code_style.code = true;
                push_span(spans, inner, &code_style);
                index += count + end + count;
                continue;
            }
            buffer.push_str(&delimiter);
            index += count;
            continue;
        }

        if character == '!'
            && rest.starts_with("![")
            && let Some((label, url, consumed)) = parse_link(&rest[1..])
        {
            flush(&mut buffer, &style, spans);
            let mut link_style = style.clone();
            link_style.link = true;
            let display = if label.trim().is_empty() { url } else { label };
            parse_inline_into(display, link_style, spans);
            index += 1 + consumed;
            continue;
        }

        if character == '['
            && let Some((label, url, consumed)) = parse_link(rest)
        {
            flush(&mut buffer, &style, spans);
            let mut link_style = style.clone();
            link_style.link = true;
            let display = if label.trim().is_empty() { url } else { label };
            parse_inline_into(display, link_style, spans);
            index += consumed;
            continue;
        }

        if rest.starts_with("**") || rest.starts_with("__") {
            let delimiter = &rest[..2];
            if let Some(end) = find_unescaped(&rest[2..], delimiter)
                && end > 0
            {
                flush(&mut buffer, &style, spans);
                let mut bold_style = style.clone();
                bold_style.bold = true;
                parse_inline_into(&rest[2..2 + end], bold_style, spans);
                index += 2 + end + 2;
                continue;
            }
        }

        if let Some(after_open) = rest.strip_prefix("~~")
            && let Some(end) = find_unescaped(after_open, "~~")
            && end > 0
        {
            flush(&mut buffer, &style, spans);
            let mut strike_style = style.clone();
            strike_style.strike = true;
            parse_inline_into(&after_open[..end], strike_style, spans);
            index += 2 + end + 2;
            continue;
        }

        if character == '*' || character == '_' {
            let previous = input[..index].chars().next_back();
            let next = rest[1..].chars().next();
            let can_open = next.is_some_and(|value| !value.is_whitespace())
                && (character != '_'
                    || previous.is_none_or(|value| !value.is_alphanumeric()));
            if can_open {
                let delimiter = if character == '*' { "*" } else { "_" };
                if let Some(end) = find_unescaped(&rest[1..], delimiter) {
                    let inner = &rest[1..1 + end];
                    let next_after = rest[1 + end + 1..].chars().next();
                    let can_close = !inner.trim().is_empty()
                        && !inner.ends_with(char::is_whitespace)
                        && (character != '_'
                            || next_after.is_none_or(|value| !value.is_alphanumeric()));
                    if can_close {
                        flush(&mut buffer, &style, spans);
                        let mut italic_style = style.clone();
                        italic_style.italic = true;
                        parse_inline_into(inner, italic_style, spans);
                        index += 1 + end + 1;
                        continue;
                    }
                }
            }
        }

        buffer.push(character);
        index += character.len_utf8();
    }
    flush(&mut buffer, &style, spans);
}

fn parse_link(rest: &str) -> Option<(&str, &str, usize)> {
    if !rest.starts_with('[') {
        return None;
    }
    let closing = find_unescaped(&rest[1..], "]")? + 1;
    let after = rest.get(closing + 1..)?;
    let url_body = after.strip_prefix('(')?;
    let url_end = find_unescaped(url_body, ")")?;
    let label = &rest[1..closing];
    let mut url = url_body[..url_end].trim();
    if url.starts_with('<') && url.ends_with('>') && url.len() >= 2 {
        url = &url[1..url.len() - 1];
    }
    if let Some((link, _)) = url.split_once(char::is_whitespace) {
        url = link;
    }
    Some((label, url, closing + 1 + url_end + 2))
}

fn find_unescaped(haystack: &str, needle: &str) -> Option<usize> {
    if needle.is_empty() {
        return Some(0);
    }
    let mut index = 0usize;
    while index <= haystack.len().saturating_sub(needle.len()) {
        let rest = &haystack[index..];
        if rest.starts_with(needle) {
            return Some(index);
        }
        let Some(character) = rest.chars().next() else {
            break;
        };
        if character == '\\' {
            index += 1;
            if let Some(next) = haystack[index..].chars().next() {
                index += next.len_utf8();
            }
            continue;
        }
        index += character.len_utf8();
    }
    None
}

fn find_math_close(haystack: &str) -> Option<usize> {
    let mut index = 0usize;
    let mut previous: Option<char> = None;
    while index < haystack.len() {
        let rest = &haystack[index..];
        let character = rest.chars().next()?;
        if character == '\\' {
            index += 1;
            if let Some(next) = haystack[index..].chars().next() {
                index += next.len_utf8();
                previous = Some(next);
            }
            continue;
        }
        if character == '$' {
            if previous.is_some_and(|value| !value.is_whitespace()) {
                return Some(index);
            }
            return None;
        }
        if character == '\n' {
            return None;
        }
        previous = Some(character);
        index += character.len_utf8();
    }
    None
}

#[cfg(test)]
mod tests {
    use super::*;

    fn plain_text(input: &str) -> String {
        parse(input)
            .into_iter()
            .map(|block| {
                block
                    .spans
                    .into_iter()
                    .map(|span| span.text)
                    .collect::<String>()
            })
            .collect::<Vec<_>>()
            .join("\n")
    }

    #[test]
    fn renders_bold_lists_and_latex_as_text() {
        let blocks = parse(
            "**Yes, I can do that.**\n\n1. **Choose a topic**\n2. Explain $E = mc^2$\n\n* x^2 + y^2 = z^2",
        );
        assert_eq!(blocks[0].kind, BlockKind::Paragraph);
        assert!(
            blocks[0]
                .spans
                .iter()
                .any(|span| span.style.bold && span.text == "Yes, I can do that.")
        );
        assert_eq!(
            blocks.iter().filter(|block| matches!(block.kind, BlockKind::List { .. })).count(),
            3
        );
        let text = plain_text("**Yes** and $E = mc^2$");
        assert_eq!(text, "Yes and E = mc²");
        assert_eq!(
            plain_text("The formula $x_i^2$ and $\\frac{a}{b}$"),
            "The formula xᵢ² and a/b"
        );
    }

    #[test]
    fn fenced_code_and_display_math_stay_separate_blocks() {
        let blocks = parse("```python\nprint('**not bold**')\n```\n\n$$\\frac{E}{m}$$\n");
        assert!(matches!(blocks[0].kind, BlockKind::Code));
        assert!(blocks[0].spans[0].style.code);
        assert_eq!(blocks[0].spans[0].text, "print('**not bold**')");
        assert_eq!(blocks[1].kind, BlockKind::DisplayMath);
        assert_eq!(blocks[1].spans[0].text, "E/m");
    }

    #[test]
    fn headings_quotes_rules_and_links_are_recognized() {
        let blocks = parse("## Title\n\n> Quote\n\n---\n\n[Source](https://example.com/a?b=1)");
        assert_eq!(blocks[0].kind, BlockKind::Heading(2));
        assert_eq!(blocks[1].kind, BlockKind::Quote);
        assert!(blocks[1].spans[0].style.accent);
        assert!(!blocks[1].spans[1].style.accent);
        assert_eq!(blocks[2].kind, BlockKind::Rule);
        assert!(blocks[2].spans[0].style.accent);
        assert!(blocks[3].spans.iter().any(|span| span.style.link && span.text == "Source"));
    }

    #[test]
    fn list_markers_use_hanging_indent_tabs_without_tinting_item_body() {
        let blocks = parse("- First item\n  continues neatly\n12. Second item");
        assert_eq!(blocks.len(), 2);
        assert_eq!(
            blocks[0].kind,
            BlockKind::List {
                depth: 0,
                ordered: false,
                marker_chars: 2,
            }
        );
        assert_eq!(blocks[0].spans[0].text, "•\t");
        assert!(blocks[0].spans[0].style.accent);
        assert!(!blocks[0].spans[1].style.accent);
        assert_eq!(blocks[0].spans[1].text, "First item continues neatly");

        assert_eq!(
            blocks[1].kind,
            BlockKind::List {
                depth: 0,
                ordered: true,
                marker_chars: 4,
            }
        );
        assert_eq!(blocks[1].spans[0].text, "12.\t");
        assert!(blocks[1].spans[0].style.accent);
        assert!(!blocks[1].spans[1].style.accent);
    }

    #[test]
    fn currency_dollars_are_not_math() {
        assert_eq!(plain_text("It costs $5 and $10."), "It costs $5 and $10.");
        assert_eq!(plain_text("Escaped \\$x\\$ stays."), "Escaped $x$ stays.");
    }

    #[test]
    fn split_math_commands_handle_scripts_and_symbols() {
        assert_eq!(latex::render("\\sum_{i=1}^{n} i = \\frac{n(n+1)}{2}"), "∑ᵢ₌₁ⁿ i = (n(n+1))/2");
        assert_eq!(latex::render("\\sqrt{x^2 + y^2}"), "√(x² + y²)");
        assert_eq!(latex::render("\\alpha \\leq \\beta \\times 10^6"), "α ≤ β × 10⁶");
    }

    #[test]
    fn plain_argument_parses_tables_without_losing_cells() {
        let blocks = parse("| Name | Wert |\n|---|---|\n| A | **2** |");
        assert_eq!(blocks.len(), 2);
        assert!(blocks.iter().all(|block| block.kind == BlockKind::Table));
        assert_eq!(plain_text("| Name | Wert |\n|---|---|\n| A | **2** |"), "Name │ Wert\nA │ 2");
    }
}
