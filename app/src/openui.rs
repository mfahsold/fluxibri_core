//! Native Rust + AppKit Studio Glossy OpenUI-Lang Subset v1 parser and renderer.
//!
//! Matches `fluxibri/openui.py` 1:1 on syntax, primitives, streaming tolerance,
//! and fail-closed safety bounds (`MAX_BLOCK_BYTES`, `MAX_AST_NODES`, `MAX_DEPTH`).
//! Renders 100% native AppKit controls styled strictly from `crate::theme::*`
//! tokens (`DESIGN.md` Minimalist Studio Glossy + IBM Carbon telemetry discipline).

use crate::theme::{CYAN, INK, INK_2, LIME, ORANGE, PAPER, PINK, Rgb, VIOLET, YELLOW};
use crate::views::{
    Canvas, attach_hover_tracking, bubble_text_view, description, draw_gloss_lacquer,
    dynamic_color, glide_alpha, gradient, increase_contrast, is_dark, label, link_color,
    measure_text_view_height, mix_rgb, rect, reduce_motion, reduce_transparency, set_bubble_text,
    status_error_color, status_ok_color, string, tabular_digits, themed, wrapping_height,
    wrapping_text,
};
use objc2::rc::Retained;
use objc2::runtime::AnyObject;
use objc2::{DefinedClass, MainThreadMarker, MainThreadOnly, define_class, msg_send, sel};
use objc2_app_kit::*;
use objc2_foundation::{NSPoint, NSRect, NSSize};
use std::cell::{Cell, RefCell};
use std::collections::HashMap;

pub const MAX_BLOCK_BYTES: usize = 16 * 1024;
pub const MAX_AST_NODES: usize = 64;
pub const MAX_DEPTH: usize = 6;
const MAX_TABLE_COLS: usize = 12;
const MAX_TABLE_ROWS: usize = 64;
const MAX_LIST_ITEMS: usize = 64;
const MAX_PARSER_DEPTH: usize = 16;

// Spacing tokens strictly on the 4/8/12/16/20 scale (DESIGN.md Section 3).
const SPACE_XS: f64 = 4.0;
const SPACE_SM: f64 = 8.0;
const SPACE_MD: f64 = 12.0;
const SPACE_LG: f64 = 16.0;
const CARD_RADIUS: f64 = 14.0;
const TILE_RADIUS: f64 = 12.0;
const BADGE_HEIGHT: f64 = 22.0;
const BAR_TRACK_HEIGHT: f64 = 10.0;
const CALLOUT_ACCENT_W: f64 = 3.5;

// ---------------------------------------------------------------------------
// OpenUI-Lang v1 typed model
// ---------------------------------------------------------------------------

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
pub enum Tone {
    #[default]
    Default,
    Accent,
    Ok,
    Warn,
    Error,
    Info,
}

impl Tone {
    pub fn parse(raw: &str) -> Self {
        match raw.trim().to_ascii_lowercase().as_str() {
            "accent" => Self::Accent,
            "ok" | "success" | "good" => Self::Ok,
            "warn" | "warning" | "caution" => Self::Warn,
            "error" | "err" | "danger" | "fail" => Self::Error,
            "info" => Self::Info,
            _ => Self::Default,
        }
    }
}

#[derive(Clone, Debug, PartialEq)]
pub struct OpenUIDocument {
    pub root: Node,
}

#[derive(Clone, Debug, PartialEq)]
pub enum Node {
    Stack {
        children: Vec<Node>,
    },
    Card {
        title: String,
        subtitle: Option<String>,
        children: Vec<Node>,
    },
    MetricRow {
        items: Vec<MetricItem>,
    },
    Table {
        columns: Vec<String>,
        rows: Vec<Vec<String>>,
    },
    BarChart {
        title: String,
        items: Vec<BarItem>,
    },
    Callout {
        title: String,
        text: String,
        tone: Tone,
    },
    BadgeRow {
        items: Vec<BadgeItem>,
    },
    List {
        items: Vec<String>,
    },
}

#[derive(Clone, Debug, PartialEq)]
pub struct MetricItem {
    pub label: String,
    pub value: String,
    pub delta: Option<String>,
    pub tone: Tone,
}

#[derive(Clone, Debug, PartialEq)]
pub struct BarItem {
    pub label: String,
    pub value: f64,
    pub max: Option<f64>,
    pub unit: Option<String>,
    pub tone: Tone,
}

#[derive(Clone, Debug, PartialEq)]
pub struct BadgeItem {
    pub text: String,
    pub tone: Tone,
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub enum RawSegment {
    Markdown(String),
    OpenUI {
        block: String,
        raw_fenced: String,
        closed: bool,
    },
}

#[derive(Clone, Debug, PartialEq)]
pub enum MessageSegment {
    Markdown(String),
    OpenUI(OpenUIDocument),
}

// ---------------------------------------------------------------------------
// Fence splitter & message segmentation
// ---------------------------------------------------------------------------

fn detect_fence_open(line: &str) -> Option<(char, usize, &str)> {
    let leading = line.trim_start_matches([' ', '\t']);
    let fence_char = leading.chars().next()?;
    if fence_char != '`' && fence_char != '~' {
        return None;
    }
    let fence_len = leading.chars().take_while(|ch| *ch == fence_char).count();
    if fence_len < 3 {
        return None;
    }
    let info = &leading[fence_len..];
    // Per CommonMark, backtick code fence info strings cannot contain backticks.
    if fence_char == '`' && info.contains('`') {
        return None;
    }
    Some((fence_char, fence_len, info.trim()))
}

fn is_fence_close(line: &str, fence_char: char, fence_len: usize) -> bool {
    let leading = line.trim_start_matches([' ', '\t']);
    let count = leading.chars().take_while(|ch| *ch == fence_char).count();
    count >= fence_len && leading[count..].trim().is_empty()
}

fn is_openui_info(info: &str) -> bool {
    let token = info.split_whitespace().next().unwrap_or("");
    token.eq_ignore_ascii_case("openui") || token.eq_ignore_ascii_case("openui-lang")
}

/// Split an assistant answer into ordered Markdown prose and fenced ```` ```openui ```` blocks.
/// Respects nested non-OpenUI code fences so an OpenUI snippet inside another fence is untouched.
pub fn split_openui_segments(text: &str) -> Vec<RawSegment> {
    let normalized = text.replace("\r\n", "\n").replace('\r', "\n");
    let lines: Vec<&str> = normalized.split('\n').collect();
    let mut segments: Vec<RawSegment> = Vec::new();
    let mut md_lines: Vec<&str> = Vec::new();
    let mut other_fence: Option<(char, usize)> = None;
    let mut i = 0usize;

    let flush_md = |md_lines: &mut Vec<&str>, segments: &mut Vec<RawSegment>| {
        if md_lines.is_empty() {
            return;
        }
        let joined = md_lines.join("\n");
        md_lines.clear();
        if !joined.trim().is_empty() {
            segments.push(RawSegment::Markdown(joined));
        }
    };

    while i < lines.len() {
        let line = lines[i];
        if let Some((fchar, flen)) = other_fence {
            md_lines.push(line);
            if is_fence_close(line, fchar, flen) {
                other_fence = None;
            }
            i += 1;
            continue;
        }
        if let Some((fchar, flen, info)) = detect_fence_open(line) {
            if is_openui_info(info) {
                flush_md(&mut md_lines, &mut segments);
                let opener = line;
                let mut body_lines: Vec<&str> = Vec::new();
                let mut closed = false;
                let mut closer: Option<&str> = None;
                i += 1;
                while i < lines.len() {
                    if is_fence_close(lines[i], fchar, flen) {
                        closed = true;
                        closer = Some(lines[i]);
                        i += 1;
                        break;
                    }
                    body_lines.push(lines[i]);
                    i += 1;
                }
                let block = body_lines.join("\n");
                let mut raw_fenced = String::with_capacity(opener.len() + block.len() + 16);
                raw_fenced.push_str(opener);
                if !body_lines.is_empty() {
                    raw_fenced.push('\n');
                    raw_fenced.push_str(&block);
                }
                if let Some(close_line) = closer {
                    raw_fenced.push('\n');
                    raw_fenced.push_str(close_line);
                }
                segments.push(RawSegment::OpenUI {
                    block,
                    raw_fenced,
                    closed,
                });
                continue;
            }
            other_fence = Some((fchar, flen));
        }
        md_lines.push(line);
        i += 1;
    }
    flush_md(&mut md_lines, &mut segments);
    segments
}

/// Segment a full assistant message into ordered Markdown prose and parsed OpenUI documents.
/// Any malformed, empty, or over-limit OpenUI block fails closed back to its Markdown fence.
pub fn parse_message_segments(text: &str, allow_streaming: bool) -> Vec<MessageSegment> {
    let raw = split_openui_segments(text);
    if raw
        .iter()
        .all(|segment| matches!(segment, RawSegment::Markdown(_)))
    {
        return if text.trim().is_empty() {
            Vec::new()
        } else {
            vec![MessageSegment::Markdown(text.to_owned())]
        };
    }

    let mut out: Vec<MessageSegment> = Vec::new();
    let mut any_openui = false;
    for segment in raw {
        match segment {
            RawSegment::Markdown(md) => push_markdown_segment(&mut out, md),
            RawSegment::OpenUI {
                block,
                raw_fenced,
                closed,
            } => {
                let streaming = allow_streaming && !closed;
                if let Some(doc) = parse_openui_block(&block, streaming) {
                    any_openui = true;
                    out.push(MessageSegment::OpenUI(doc));
                } else {
                    push_markdown_segment(&mut out, raw_fenced);
                }
            }
        }
    }
    if !any_openui {
        // Preserve original text verbatim when every block failed closed.
        return if text.trim().is_empty() {
            Vec::new()
        } else {
            vec![MessageSegment::Markdown(text.to_owned())]
        };
    }
    out
}

fn push_markdown_segment(out: &mut Vec<MessageSegment>, md: String) {
    if md.trim().is_empty() {
        return;
    }
    if let Some(MessageSegment::Markdown(existing)) = out.last_mut() {
        existing.push_str("\n\n");
        existing.push_str(&md);
    } else {
        out.push(MessageSegment::Markdown(md));
    }
}

// ---------------------------------------------------------------------------
// OpenUI-Lang v1 statement splitter, lexer, parser & cycle-safe resolver
// ---------------------------------------------------------------------------

#[derive(Clone, Debug)]
enum Token {
    Ident(String),
    String(String),
    Number(f64),
    LParen,
    RParen,
    LBracket,
    RBracket,
    Comma,
    Equals,
}

#[derive(Clone, Debug)]
enum Expr {
    String(String),
    Number(f64),
    Bool(bool),
    Null,
    List(Vec<Expr>),
    Call {
        name: String,
        pos: Vec<Expr>,
        kwargs: Vec<(String, Expr)>,
    },
    Ref(String),
}

#[derive(Clone, Debug)]
enum Stmt {
    Binding { name: String, expr: Expr },
    Expr(Expr),
}

fn split_statements(block: &str, streaming: bool) -> Option<Vec<String>> {
    let mut statements = Vec::new();
    let mut current = String::new();
    let mut paren_depth = 0usize;
    let mut bracket_depth = 0usize;
    let mut in_string: Option<char> = None;
    let mut escaped = false;

    let chars: Vec<char> = block.chars().collect();
    let mut i = 0usize;
    while i < chars.len() {
        let ch = chars[i];
        if let Some(quote) = in_string {
            current.push(ch);
            if escaped {
                escaped = false;
            } else if ch == '\\' {
                escaped = true;
            } else if ch == quote {
                in_string = None;
            }
            i += 1;
            continue;
        }

        // Line comments (`#` or `//`) outside strings.
        if ch == '#' || (ch == '/' && chars.get(i + 1) == Some(&'/')) {
            while i < chars.len() && chars[i] != '\n' {
                i += 1;
            }
            continue;
        }

        match ch {
            '"' | '\'' => {
                in_string = Some(ch);
                current.push(ch);
            }
            '(' => {
                paren_depth += 1;
                if paren_depth > MAX_PARSER_DEPTH {
                    return None;
                }
                current.push(ch);
            }
            ')' => {
                if paren_depth == 0 {
                    return None;
                }
                paren_depth -= 1;
                current.push(ch);
            }
            '[' => {
                bracket_depth += 1;
                if bracket_depth > MAX_PARSER_DEPTH {
                    return None;
                }
                current.push(ch);
            }
            ']' => {
                if bracket_depth == 0 {
                    return None;
                }
                bracket_depth -= 1;
                current.push(ch);
            }
            '\n' | ';' if paren_depth == 0 && bracket_depth == 0 => {
                let trimmed = current.trim();
                if !trimmed.is_empty() {
                    statements.push(trimmed.to_owned());
                }
                current.clear();
            }
            _ => current.push(ch),
        }
        i += 1;
    }

    let trailing = current.trim();
    if !trailing.is_empty() {
        if paren_depth > 0 || bracket_depth > 0 || in_string.is_some() {
            if !streaming {
                return None;
            }
            // Drop incomplete trailing streaming statement cleanly.
        } else {
            statements.push(trailing.to_owned());
        }
    }
    Some(statements)
}

fn tokenize(input: &str) -> Option<Vec<Token>> {
    let mut tokens = Vec::new();
    let chars: Vec<char> = input.chars().collect();
    let mut i = 0usize;

    while i < chars.len() {
        let ch = chars[i];
        if ch.is_whitespace() {
            i += 1;
            continue;
        }
        if ch == '#' || (ch == '/' && chars.get(i + 1) == Some(&'/')) {
            while i < chars.len() && chars[i] != '\n' {
                i += 1;
            }
            continue;
        }
        match ch {
            '(' => {
                tokens.push(Token::LParen);
                i += 1;
            }
            ')' => {
                tokens.push(Token::RParen);
                i += 1;
            }
            '[' => {
                tokens.push(Token::LBracket);
                i += 1;
            }
            ']' => {
                tokens.push(Token::RBracket);
                i += 1;
            }
            ',' => {
                tokens.push(Token::Comma);
                i += 1;
            }
            '=' => {
                tokens.push(Token::Equals);
                i += 1;
            }
            '"' | '\'' => {
                let quote = ch;
                i += 1;
                let mut value = String::new();
                let mut closed = false;
                while i < chars.len() {
                    let c = chars[i];
                    if c == '\\' {
                        i += 1;
                        let next = *chars.get(i)?;
                        match next {
                            'n' => value.push('\n'),
                            't' => value.push('\t'),
                            'r' => value.push('\r'),
                            '\\' => value.push('\\'),
                            '"' => value.push('"'),
                            '\'' => value.push('\''),
                            other => {
                                value.push('\\');
                                value.push(other);
                            }
                        }
                        i += 1;
                    } else if c == quote {
                        closed = true;
                        i += 1;
                        break;
                    } else {
                        value.push(c);
                        i += 1;
                    }
                }
                if !closed {
                    return None;
                }
                tokens.push(Token::String(value));
            }
            '-' | '0'..='9' => {
                let start = i;
                if ch == '-' {
                    i += 1;
                    if !chars.get(i).is_some_and(char::is_ascii_digit) {
                        return None;
                    }
                }
                while i < chars.len() && chars[i].is_ascii_digit() {
                    i += 1;
                }
                if chars.get(i) == Some(&'.') {
                    i += 1;
                    if !chars.get(i).is_some_and(char::is_ascii_digit) {
                        return None;
                    }
                    while i < chars.len() && chars[i].is_ascii_digit() {
                        i += 1;
                    }
                }
                let raw: String = chars[start..i].iter().collect();
                let parsed: f64 = raw.parse().ok()?;
                if !parsed.is_finite() {
                    return None;
                }
                tokens.push(Token::Number(parsed));
            }
            c if c.is_ascii_alphabetic() || c == '_' => {
                let start = i;
                i += 1;
                while i < chars.len() && (chars[i].is_ascii_alphanumeric() || chars[i] == '_') {
                    i += 1;
                }
                let ident: String = chars[start..i].iter().collect();
                tokens.push(Token::Ident(ident));
            }
            _ => return None,
        }
    }
    Some(tokens)
}

struct Parser<'a> {
    tokens: &'a [Token],
    pos: usize,
    call_count: &'a mut usize,
    depth: usize,
}

impl<'a> Parser<'a> {
    fn peek(&self) -> Option<&'a Token> {
        self.tokens.get(self.pos)
    }

    fn peek_next(&self) -> Option<&'a Token> {
        self.tokens.get(self.pos + 1)
    }

    fn next(&mut self) -> Option<&'a Token> {
        let token = self.tokens.get(self.pos)?;
        self.pos += 1;
        Some(token)
    }

    fn parse_stmt(&mut self) -> Option<Stmt> {
        if let (Some(Token::Ident(name)), Some(Token::Equals)) = (self.peek(), self.peek_next()) {
            let binding_name = name.clone();
            self.pos += 2;
            let expr = self.parse_expr()?;
            if self.pos != self.tokens.len() {
                return None;
            }
            Some(Stmt::Binding {
                name: binding_name,
                expr,
            })
        } else {
            let expr = self.parse_expr()?;
            if self.pos != self.tokens.len() {
                return None;
            }
            Some(Stmt::Expr(expr))
        }
    }

    fn parse_expr(&mut self) -> Option<Expr> {
        if self.depth >= MAX_PARSER_DEPTH {
            return None;
        }
        self.depth += 1;
        let result = self.parse_expr_inner();
        self.depth -= 1;
        result
    }

    fn parse_expr_inner(&mut self) -> Option<Expr> {
        match self.next()? {
            Token::String(s) => Some(Expr::String(s.clone())),
            Token::Number(n) => Some(Expr::Number(*n)),
            Token::LBracket => {
                let mut items = Vec::new();
                while !matches!(self.peek(), Some(Token::RBracket)) {
                    items.push(self.parse_expr()?);
                    match self.peek() {
                        Some(Token::Comma) => {
                            self.pos += 1;
                            if matches!(self.peek(), Some(Token::RBracket)) {
                                break;
                            }
                        }
                        Some(Token::RBracket) => break,
                        _ => return None,
                    }
                }
                if !matches!(self.next(), Some(Token::RBracket)) {
                    return None;
                }
                Some(Expr::List(items))
            }
            Token::Ident(name) => {
                if matches!(self.peek(), Some(Token::LParen)) {
                    self.pos += 1;
                    *self.call_count += 1;
                    if *self.call_count > MAX_AST_NODES {
                        return None;
                    }
                    let mut pos_args = Vec::new();
                    let mut kwargs = Vec::new();
                    while !matches!(self.peek(), Some(Token::RParen)) {
                        if let (Some(Token::Ident(key)), Some(Token::Equals)) =
                            (self.peek(), self.peek_next())
                        {
                            let key_name = key.clone();
                            self.pos += 2;
                            let val = self.parse_expr()?;
                            kwargs.push((key_name, val));
                        } else {
                            if !kwargs.is_empty() {
                                // Positional arg after keyword arg is invalid.
                                return None;
                            }
                            pos_args.push(self.parse_expr()?);
                        }
                        match self.peek() {
                            Some(Token::Comma) => {
                                self.pos += 1;
                                if matches!(self.peek(), Some(Token::RParen)) {
                                    break;
                                }
                            }
                            Some(Token::RParen) => break,
                            _ => return None,
                        }
                    }
                    if !matches!(self.next(), Some(Token::RParen)) {
                        return None;
                    }
                    Some(Expr::Call {
                        name: name.clone(),
                        pos: pos_args,
                        kwargs,
                    })
                } else {
                    match name.as_str() {
                        "true" | "True" => Some(Expr::Bool(true)),
                        "false" | "False" => Some(Expr::Bool(false)),
                        "null" | "None" => Some(Expr::Null),
                        _ => Some(Expr::Ref(name.clone())),
                    }
                }
            }
            _ => None,
        }
    }
}

enum EvalError {
    Invalid,
    UnresolvedStreaming,
}

struct Resolver<'a> {
    bindings: HashMap<&'a str, &'a Expr>,
    streaming: bool,
    resolved_nodes: usize,
    visiting: Vec<&'a str>,
}

impl<'a> Resolver<'a> {
    fn bump_node(&mut self) -> Result<(), EvalError> {
        self.resolved_nodes += 1;
        if self.resolved_nodes > MAX_AST_NODES {
            Err(EvalError::Invalid)
        } else {
            Ok(())
        }
    }

    fn deref<'b>(&mut self, expr: &'a Expr, depth: usize) -> Result<(&'a Expr, Vec<&'a str>), EvalError>
    where
        'a: 'b,
    {
        let mut current = expr;
        let mut pushed = Vec::new();
        let mut hops = 0usize;
        while let Expr::Ref(name) = current {
            let key = name.as_str();
            if self.visiting.contains(&key) || pushed.contains(&key) {
                return Err(EvalError::Invalid);
            }
            hops += 1;
            if depth + hops > MAX_DEPTH + 2 {
                return Err(EvalError::Invalid);
            }
            let Some(&target) = self.bindings.get(key) else {
                return if self.streaming {
                    Err(EvalError::UnresolvedStreaming)
                } else {
                    Err(EvalError::Invalid)
                };
            };
            pushed.push(key);
            current = target;
        }
        Ok((current, pushed))
    }

    fn with_pushed<T>(
        &mut self,
        pushed: Vec<&'a str>,
        f: impl FnOnce(&mut Self) -> Result<T, EvalError>,
    ) -> Result<T, EvalError> {
        let count = pushed.len();
        self.visiting.extend(pushed);
        let result = f(self);
        self.visiting.truncate(self.visiting.len().saturating_sub(count));
        result
    }

    fn eval_scalar_string(&mut self, expr: &'a Expr, depth: usize) -> Result<String, EvalError> {
        let (resolved, pushed) = self.deref(expr, depth)?;
        self.with_pushed(pushed, |_| match resolved {
            Expr::String(s) => Ok(s.clone()),
            Expr::Number(n) => Ok(format_number(*n)),
            Expr::Bool(b) => Ok(if *b { "true".into() } else { "false".into() }),
            _ => Err(EvalError::Invalid),
        })
    }

    fn eval_opt_string(&mut self, expr: &'a Expr, depth: usize) -> Result<Option<String>, EvalError> {
        let (resolved, pushed) = self.deref(expr, depth)?;
        self.with_pushed(pushed, |_| match resolved {
            Expr::Null => Ok(None),
            Expr::String(s) => {
                let trimmed = s.trim();
                Ok((!trimmed.is_empty()).then(|| s.clone()))
            }
            Expr::Number(n) => Ok(Some(format_number(*n))),
            Expr::Bool(b) => Ok(Some(if *b { "true".into() } else { "false".into() })),
            _ => Err(EvalError::Invalid),
        })
    }

    fn eval_number(&mut self, expr: &'a Expr, depth: usize) -> Result<f64, EvalError> {
        let (resolved, pushed) = self.deref(expr, depth)?;
        self.with_pushed(pushed, |_| match resolved {
            Expr::Number(n) if n.is_finite() => Ok(*n),
            Expr::String(s) => s
                .trim()
                .parse::<f64>()
                .ok()
                .filter(|v| v.is_finite())
                .ok_or(EvalError::Invalid),
            _ => Err(EvalError::Invalid),
        })
    }

    fn eval_opt_number(&mut self, expr: &'a Expr, depth: usize) -> Result<Option<f64>, EvalError> {
        let (resolved, pushed) = self.deref(expr, depth)?;
        self.with_pushed(pushed, |_| match resolved {
            Expr::Null => Ok(None),
            Expr::Number(n) if n.is_finite() => Ok(Some(*n)),
            Expr::String(s) => {
                let trimmed = s.trim();
                if trimmed.is_empty() {
                    Ok(None)
                } else {
                    trimmed
                        .parse::<f64>()
                        .ok()
                        .filter(|v| v.is_finite())
                        .map(Some)
                        .ok_or(EvalError::Invalid)
                }
            }
            _ => Err(EvalError::Invalid),
        })
    }

    fn eval_string_list(&mut self, expr: &'a Expr, depth: usize, limit: usize) -> Result<Vec<String>, EvalError> {
        let (resolved, pushed) = self.deref(expr, depth)?;
        self.with_pushed(pushed, |this| match resolved {
            Expr::List(items) => {
                if items.len() > limit {
                    return Err(EvalError::Invalid);
                }
                let mut out = Vec::with_capacity(items.len());
                for item in items {
                    out.push(this.eval_scalar_string(item, depth + 1)?);
                }
                Ok(out)
            }
            _ => Err(EvalError::Invalid),
        })
    }

    fn eval_node_list(&mut self, expr: &'a Expr, depth: usize) -> Result<Vec<Node>, EvalError> {
        let (resolved, pushed) = self.deref(expr, depth)?;
        self.with_pushed(pushed, |this| match resolved {
            Expr::List(items) => {
                let mut children = Vec::new();
                for item in items {
                    match this.eval_node(item, depth) {
                        Ok(node) => children.push(node),
                        Err(EvalError::UnresolvedStreaming) => continue,
                        Err(EvalError::Invalid) => return Err(EvalError::Invalid),
                    }
                }
                Ok(children)
            }
            Expr::Call { .. } => match this.eval_node(resolved, depth) {
                Ok(node) => Ok(vec![node]),
                Err(EvalError::UnresolvedStreaming) => Ok(Vec::new()),
                Err(EvalError::Invalid) => Err(EvalError::Invalid),
            },
            _ => Err(EvalError::Invalid),
        })
    }

    fn eval_metric(&mut self, expr: &'a Expr, depth: usize) -> Result<MetricItem, EvalError> {
        if depth > MAX_DEPTH {
            return Err(EvalError::Invalid);
        }
        let (resolved, pushed) = self.deref(expr, depth)?;
        self.with_pushed(pushed, |this| {
            let Expr::Call { name, pos, kwargs } = resolved else {
                return Err(EvalError::Invalid);
            };
            if name != "Metric" {
                return Err(EvalError::Invalid);
            }
            this.bump_node()?;
            let label_expr = arg_at(pos, kwargs, 0, &["label"]).ok_or(EvalError::Invalid)?;
            let value_expr = arg_at(pos, kwargs, 1, &["value"]).ok_or(EvalError::Invalid)?;
            let delta_expr = arg_at(pos, kwargs, 2, &["delta"]);
            let tone_expr = arg_at(pos, kwargs, 3, &["tone"]);
            let label = this.eval_scalar_string(label_expr, depth + 1)?;
            let value = this.eval_scalar_string(value_expr, depth + 1)?;
            let delta = match delta_expr {
                Some(e) => this.eval_opt_string(e, depth + 1)?,
                None => None,
            };
            let tone = match tone_expr {
                Some(e) => this
                    .eval_opt_string(e, depth + 1)?
                    .map_or(Tone::Default, |s| Tone::parse(&s)),
                None => Tone::Default,
            };
            Ok(MetricItem {
                label,
                value,
                delta,
                tone,
            })
        })
    }

    fn eval_bar(&mut self, expr: &'a Expr, depth: usize) -> Result<BarItem, EvalError> {
        if depth > MAX_DEPTH {
            return Err(EvalError::Invalid);
        }
        let (resolved, pushed) = self.deref(expr, depth)?;
        self.with_pushed(pushed, |this| {
            let Expr::Call { name, pos, kwargs } = resolved else {
                return Err(EvalError::Invalid);
            };
            if name != "Bar" {
                return Err(EvalError::Invalid);
            }
            this.bump_node()?;
            let label_expr = arg_at(pos, kwargs, 0, &["label"]).ok_or(EvalError::Invalid)?;
            let value_expr = arg_at(pos, kwargs, 1, &["value"]).ok_or(EvalError::Invalid)?;
            let max_expr = arg_at(pos, kwargs, 2, &["max"]);
            let unit_expr = arg_at(pos, kwargs, 3, &["unit"]);
            let tone_expr = arg_at(pos, kwargs, 4, &["tone"]);
            let label = this.eval_scalar_string(label_expr, depth + 1)?;
            let value = this.eval_number(value_expr, depth + 1)?;
            let max = match max_expr {
                Some(e) => this.eval_opt_number(e, depth + 1)?,
                None => None,
            };
            let unit = match unit_expr {
                Some(e) => this.eval_opt_string(e, depth + 1)?,
                None => None,
            };
            let tone = match tone_expr {
                Some(e) => this
                    .eval_opt_string(e, depth + 1)?
                    .map_or(Tone::Default, |s| Tone::parse(&s)),
                None => Tone::Default,
            };
            Ok(BarItem {
                label,
                value,
                max,
                unit,
                tone,
            })
        })
    }

    fn eval_badge(&mut self, expr: &'a Expr, depth: usize) -> Result<BadgeItem, EvalError> {
        if depth > MAX_DEPTH {
            return Err(EvalError::Invalid);
        }
        let (resolved, pushed) = self.deref(expr, depth)?;
        self.with_pushed(pushed, |this| match resolved {
            Expr::String(s) if !s.trim().is_empty() => {
                this.bump_node()?;
                Ok(BadgeItem {
                    text: s.clone(),
                    tone: Tone::Default,
                })
            }
            Expr::Call { name, pos, kwargs } if name == "Badge" => {
                this.bump_node()?;
                let text_expr =
                    arg_at(pos, kwargs, 0, &["text", "label"]).ok_or(EvalError::Invalid)?;
                let tone_expr = arg_at(pos, kwargs, 1, &["tone"]);
                let text = this.eval_scalar_string(text_expr, depth + 1)?;
                let tone = match tone_expr {
                    Some(e) => this
                        .eval_opt_string(e, depth + 1)?
                        .map_or(Tone::Default, |s| Tone::parse(&s)),
                    None => Tone::Default,
                };
                Ok(BadgeItem { text, tone })
            }
            _ => Err(EvalError::Invalid),
        })
    }

    fn eval_node(&mut self, expr: &'a Expr, depth: usize) -> Result<Node, EvalError> {
        if depth > MAX_DEPTH {
            return Err(EvalError::Invalid);
        }
        let (resolved, pushed) = self.deref(expr, depth)?;
        self.with_pushed(pushed, |this| {
            let Expr::Call { name, pos, kwargs } = resolved else {
                return Err(EvalError::Invalid);
            };
            match name.as_str() {
                "Stack" => {
                    this.bump_node()?;
                    let children = if let Some(kw) = kwarg(kwargs, &["children", "items"]) {
                        this.eval_node_list(kw, depth + 1)?
                    } else if pos.len() == 1 {
                        this.eval_node_list(&pos[0], depth + 1)?
                    } else if pos.len() > 1 {
                        let mut out = Vec::new();
                        for arg in pos {
                            match this.eval_node(arg, depth + 1) {
                                Ok(n) => out.push(n),
                                Err(EvalError::UnresolvedStreaming) => continue,
                                Err(EvalError::Invalid) => return Err(EvalError::Invalid),
                            }
                        }
                        out
                    } else {
                        return Err(EvalError::Invalid);
                    };
                    if children.is_empty() {
                        return Err(if this.streaming {
                            EvalError::UnresolvedStreaming
                        } else {
                            EvalError::Invalid
                        });
                    }
                    Ok(Node::Stack { children })
                }
                "Card" => {
                    this.bump_node()?;
                    let title_expr = arg_at(pos, kwargs, 0, &["title"]).ok_or(EvalError::Invalid)?;
                    let title = this.eval_scalar_string(title_expr, depth + 1)?;
                    let children_expr = arg_at(pos, kwargs, 1, &["children", "items"]);
                    let subtitle_expr = arg_at(pos, kwargs, 2, &["subtitle"]);
                    let (children, subtitle) = match (children_expr, subtitle_expr) {
                        (Some(c), s) => {
                            let kids = this.eval_node_list(c, depth + 1)?;
                            let sub = match s {
                                Some(se) => this.eval_opt_string(se, depth + 1)?,
                                None => None,
                            };
                            (kids, sub)
                        }
                        (None, Some(s)) => (Vec::new(), this.eval_opt_string(s, depth + 1)?),
                        (None, None) => return Err(EvalError::Invalid),
                    };
                    if children.is_empty() && subtitle.is_none() && this.streaming {
                        return Err(EvalError::UnresolvedStreaming);
                    }
                    Ok(Node::Card {
                        title,
                        subtitle,
                        children,
                    })
                }
                "MetricRow" => {
                    this.bump_node()?;
                    let items = if let Some(kw) = kwarg(kwargs, &["items", "children"]) {
                        let (r, p) = this.deref(kw, depth + 1)?;
                        this.with_pushed(p, |inner| match r {
                            Expr::List(list) => {
                                let mut out = Vec::new();
                                for entry in list {
                                    match inner.eval_metric(entry, depth + 1) {
                                        Ok(m) => out.push(m),
                                        Err(EvalError::UnresolvedStreaming) => continue,
                                        Err(EvalError::Invalid) => return Err(EvalError::Invalid),
                                    }
                                }
                                Ok(out)
                            }
                            _ => Ok(vec![inner.eval_metric(r, depth + 1)?]),
                        })?
                    } else if pos.len() == 1 {
                        let (r, p) = this.deref(&pos[0], depth + 1)?;
                        this.with_pushed(p, |inner| match r {
                            Expr::List(list) => {
                                let mut out = Vec::new();
                                for entry in list {
                                    match inner.eval_metric(entry, depth + 1) {
                                        Ok(m) => out.push(m),
                                        Err(EvalError::UnresolvedStreaming) => continue,
                                        Err(EvalError::Invalid) => return Err(EvalError::Invalid),
                                    }
                                }
                                Ok(out)
                            }
                            _ => Ok(vec![inner.eval_metric(r, depth + 1)?]),
                        })?
                    } else if pos.len() > 1 {
                        let mut out = Vec::new();
                        for entry in pos {
                            match this.eval_metric(entry, depth + 1) {
                                Ok(m) => out.push(m),
                                Err(EvalError::UnresolvedStreaming) => continue,
                                Err(EvalError::Invalid) => return Err(EvalError::Invalid),
                            }
                        }
                        out
                    } else {
                        return Err(EvalError::Invalid);
                    };
                    if items.is_empty() {
                        return Err(if this.streaming {
                            EvalError::UnresolvedStreaming
                        } else {
                            EvalError::Invalid
                        });
                    }
                    Ok(Node::MetricRow { items })
                }
                "Metric" => {
                    let metric = this.eval_metric(resolved, depth)?;
                    Ok(Node::MetricRow {
                        items: vec![metric],
                    })
                }
                "Table" => {
                    this.bump_node()?;
                    let cols_expr =
                        arg_at(pos, kwargs, 0, &["columns", "headers"]).ok_or(EvalError::Invalid)?;
                    let rows_expr = arg_at(pos, kwargs, 1, &["rows"]).ok_or(EvalError::Invalid)?;
                    let columns = this.eval_string_list(cols_expr, depth + 1, MAX_TABLE_COLS)?;
                    if columns.is_empty() {
                        return Err(EvalError::Invalid);
                    }
                    let (rows_resolved, rows_pushed) = this.deref(rows_expr, depth + 1)?;
                    let rows = this.with_pushed(rows_pushed, |inner| match rows_resolved {
                        Expr::List(raw_rows) => {
                            if raw_rows.len() > MAX_TABLE_ROWS {
                                return Err(EvalError::Invalid);
                            }
                            let mut out = Vec::with_capacity(raw_rows.len());
                            for row_expr in raw_rows {
                                let mut cells =
                                    inner.eval_string_list(row_expr, depth + 2, MAX_TABLE_COLS)?;
                                cells.resize(columns.len(), String::new());
                                out.push(cells);
                            }
                            Ok(out)
                        }
                        _ => Err(EvalError::Invalid),
                    })?;
                    Ok(Node::Table { columns, rows })
                }
                "BarChart" => {
                    this.bump_node()?;
                    let title_expr = arg_at(pos, kwargs, 0, &["title"]).ok_or(EvalError::Invalid)?;
                    let items_expr = arg_at(pos, kwargs, 1, &["items", "bars", "children"])
                        .ok_or(EvalError::Invalid)?;
                    let title = this.eval_scalar_string(title_expr, depth + 1)?;
                    let (resolved_items, pushed_items) = this.deref(items_expr, depth + 1)?;
                    let items = this.with_pushed(pushed_items, |inner| match resolved_items {
                        Expr::List(list) => {
                            let mut out = Vec::new();
                            for entry in list {
                                match inner.eval_bar(entry, depth + 1) {
                                    Ok(b) => out.push(b),
                                    Err(EvalError::UnresolvedStreaming) => continue,
                                    Err(EvalError::Invalid) => return Err(EvalError::Invalid),
                                }
                            }
                            Ok(out)
                        }
                        _ => Err(EvalError::Invalid),
                    })?;
                    if items.is_empty() {
                        return Err(if this.streaming {
                            EvalError::UnresolvedStreaming
                        } else {
                            EvalError::Invalid
                        });
                    }
                    Ok(Node::BarChart { title, items })
                }
                "Callout" => {
                    this.bump_node()?;
                    let title_expr = arg_at(pos, kwargs, 0, &["title"]).ok_or(EvalError::Invalid)?;
                    let text_expr = arg_at(pos, kwargs, 1, &["text", "body", "message"])
                        .ok_or(EvalError::Invalid)?;
                    let tone_expr = arg_at(pos, kwargs, 2, &["tone"]);
                    let title = this.eval_scalar_string(title_expr, depth + 1)?;
                    let text = this.eval_scalar_string(text_expr, depth + 1)?;
                    let tone = match tone_expr {
                        Some(e) => this
                            .eval_opt_string(e, depth + 1)?
                            .map_or(Tone::Default, |s| Tone::parse(&s)),
                        None => Tone::Default,
                    };
                    Ok(Node::Callout { title, text, tone })
                }
                "Badge" => {
                    let badge = this.eval_badge(resolved, depth)?;
                    Ok(Node::BadgeRow { items: vec![badge] })
                }
                "BadgeRow" => {
                    this.bump_node()?;
                    let items = if let Some(kw) = kwarg(kwargs, &["items", "children"]) {
                        let (r, p) = this.deref(kw, depth + 1)?;
                        this.with_pushed(p, |inner| match r {
                            Expr::List(list) => {
                                let mut out = Vec::new();
                                for entry in list {
                                    match inner.eval_badge(entry, depth + 1) {
                                        Ok(b) => out.push(b),
                                        Err(EvalError::UnresolvedStreaming) => continue,
                                        Err(EvalError::Invalid) => return Err(EvalError::Invalid),
                                    }
                                }
                                Ok(out)
                            }
                            _ => Ok(vec![inner.eval_badge(r, depth + 1)?]),
                        })?
                    } else if pos.len() == 1 {
                        let (r, p) = this.deref(&pos[0], depth + 1)?;
                        this.with_pushed(p, |inner| match r {
                            Expr::List(list) => {
                                let mut out = Vec::new();
                                for entry in list {
                                    match inner.eval_badge(entry, depth + 1) {
                                        Ok(b) => out.push(b),
                                        Err(EvalError::UnresolvedStreaming) => continue,
                                        Err(EvalError::Invalid) => return Err(EvalError::Invalid),
                                    }
                                }
                                Ok(out)
                            }
                            _ => Ok(vec![inner.eval_badge(r, depth + 1)?]),
                        })?
                    } else if pos.len() > 1 {
                        let mut out = Vec::new();
                        for entry in pos {
                            match this.eval_badge(entry, depth + 1) {
                                Ok(b) => out.push(b),
                                Err(EvalError::UnresolvedStreaming) => continue,
                                Err(EvalError::Invalid) => return Err(EvalError::Invalid),
                            }
                        }
                        out
                    } else {
                        return Err(EvalError::Invalid);
                    };
                    if items.is_empty() {
                        return Err(if this.streaming {
                            EvalError::UnresolvedStreaming
                        } else {
                            EvalError::Invalid
                        });
                    }
                    Ok(Node::BadgeRow { items })
                }
                "List" => {
                    this.bump_node()?;
                    let items_expr =
                        arg_at(pos, kwargs, 0, &["items", "children"]).ok_or(EvalError::Invalid)?;
                    let items = this.eval_string_list(items_expr, depth + 1, MAX_LIST_ITEMS)?;
                    if items.is_empty() {
                        return Err(EvalError::Invalid);
                    }
                    Ok(Node::List { items })
                }
                _ => Err(EvalError::Invalid),
            }
        })
    }
}

fn kwarg<'a>(kwargs: &'a [(String, Expr)], names: &[&str]) -> Option<&'a Expr> {
    kwargs
        .iter()
        .find(|(k, _)| names.iter().any(|name| k == name))
        .map(|(_, v)| v)
}

fn arg_at<'a>(
    pos: &'a [Expr],
    kwargs: &'a [(String, Expr)],
    index: usize,
    names: &[&str],
) -> Option<&'a Expr> {
    kwarg(kwargs, names).or_else(|| pos.get(index))
}

/// Parse an OpenUI-Lang v1 block into a validated `OpenUIDocument`.
/// Returns `None` (fail closed) on empty input, syntax error, unknown components,
/// cycles, or limit violations (`> 16 KB`, `> 64` nodes, `> 6` depth).
/// When `streaming == true`, tolerates an incomplete trailing line and skips
/// not-yet-defined forward references while still enforcing all safety bounds.
pub fn parse_openui_block(block: &str, streaming: bool) -> Option<OpenUIDocument> {
    if block.len() > MAX_BLOCK_BYTES {
        return None;
    }
    let normalized = block.replace("\r\n", "\n").replace('\r', "\n");
    let raw_stmts = split_statements(&normalized, streaming)?;
    if raw_stmts.is_empty() {
        return None;
    }

    let mut stmts = Vec::with_capacity(raw_stmts.len());
    let mut call_count = 0usize;
    for (idx, raw) in raw_stmts.iter().enumerate() {
        let is_last = idx + 1 == raw_stmts.len();
        let parsed = tokenize(raw).and_then(|tokens| {
            if tokens.is_empty() {
                return None;
            }
            let mut parser = Parser {
                tokens: &tokens,
                pos: 0,
                call_count: &mut call_count,
                depth: 0,
            };
            parser.parse_stmt()
        });
        match parsed {
            Some(stmt) => stmts.push(stmt),
            None if streaming && is_last => break,
            None => return None,
        }
    }
    if stmts.is_empty() {
        return None;
    }

    let mut bindings: HashMap<&str, &Expr> = HashMap::new();
    for stmt in &stmts {
        if let Stmt::Binding { name, expr } = stmt {
            bindings.insert(name.as_str(), expr);
        }
    }

    let (root_expr, root_name): (&Expr, Option<&str>) = if let Some(&expr) = bindings.get("root") {
        (expr, Some("root"))
    } else {
        match stmts.last()? {
            Stmt::Binding { name, expr } => (expr, Some(name.as_str())),
            Stmt::Expr(expr) => (expr, None),
        }
    };

    let mut resolver = Resolver {
        bindings,
        streaming,
        resolved_nodes: 0,
        visiting: root_name.into_iter().collect(),
    };
    let root = resolver.eval_node(root_expr, 1).ok()?;
    Some(OpenUIDocument { root })
}

// ---------------------------------------------------------------------------
// Formatting & quantitative cell detection helpers
// ---------------------------------------------------------------------------

pub fn format_number(value: f64) -> String {
    if !value.is_finite() {
        return "0".to_owned();
    }
    if value.abs() < 1e-9 {
        return "0".to_owned();
    }
    if (value - value.round()).abs() < 1e-9 && value.abs() < 1e12 {
        return format!("{}", value.round() as i64);
    }
    let formatted = format!("{value:.2}");
    formatted
        .trim_end_matches('0')
        .trim_end_matches('.')
        .to_owned()
}

pub fn format_bar_value(value: f64, unit: Option<&str>) -> String {
    let number = format_number(value);
    match unit.map(str::trim).filter(|u| !u.is_empty()) {
        Some("%") => format!("{number}%"),
        Some(u) => format!("{number} {u}"),
        None => number,
    }
}

/// Format a Table node as clean tab-separated values (TSV) for spreadsheet & text paste.
pub fn format_table_tsv(columns: &[String], rows: &[Vec<String>]) -> String {
    let sanitize = |cell: &str| cell.replace(['\t', '\r', '\n'], " ");
    let mut lines = Vec::with_capacity(rows.len() + 1);
    lines.push(
        columns
            .iter()
            .map(|c| sanitize(c))
            .collect::<Vec<_>>()
            .join("\t"),
    );
    for row in rows {
        let mut cells = Vec::with_capacity(columns.len());
        for col in 0..columns.len() {
            let raw = row.get(col).map(String::as_str).unwrap_or("");
            cells.push(sanitize(raw));
        }
        lines.push(cells.join("\t"));
    }
    lines.join("\n")
}

/// Format a MetricRow node as clean Markdown bullet entries.
pub fn format_metrics_markdown(items: &[MetricItem]) -> String {
    items
        .iter()
        .map(|item| match item.delta.as_deref().filter(|d| !d.trim().is_empty()) {
            Some(delta) => format!("- **{}:** {} ({})", item.label, item.value, delta),
            None => format!("- **{}:** {}", item.label, item.value),
        })
        .collect::<Vec<_>>()
        .join("\n")
}

/// Format a BarChart node as clean Markdown heading + TSV label/value lines.
pub fn format_barchart_markdown(title: &str, items: &[BarItem]) -> String {
    let mut lines = Vec::with_capacity(items.len() + 1);
    if !title.trim().is_empty() {
        lines.push(format!("### {}", title.trim()));
    }
    for item in items {
        let label = item.label.replace(['\t', '\r', '\n'], " ");
        let formatted = format_bar_value(item.value, item.unit.as_deref());
        lines.push(format!("{label}\t{formatted}"));
    }
    lines.join("\n")
}

/// Format any OpenUI node into clean Markdown/TSV text suitable for clipboard copy.
pub fn format_node_copy_text(node: &Node) -> String {
    match node {
        Node::Stack { children } => children
            .iter()
            .map(format_node_copy_text)
            .filter(|s| !s.is_empty())
            .collect::<Vec<_>>()
            .join("\n\n"),
        Node::Card {
            title,
            subtitle,
            children,
        } => {
            let mut parts = Vec::new();
            if !title.trim().is_empty() {
                parts.push(format!("### {}", title.trim()));
            }
            if let Some(sub) = subtitle.as_deref().map(str::trim).filter(|s| !s.is_empty()) {
                parts.push(format!("*{sub}*"));
            }
            for child in children {
                let text = format_node_copy_text(child);
                if !text.is_empty() {
                    parts.push(text);
                }
            }
            parts.join("\n\n")
        }
        Node::MetricRow { items } => format_metrics_markdown(items),
        Node::Table { columns, rows } => format_table_tsv(columns, rows),
        Node::BarChart { title, items } => format_barchart_markdown(title, items),
        Node::Callout { title, text, .. } => format!("> **{title}:** {text}"),
        Node::BadgeRow { items } => items
            .iter()
            .map(|b| b.text.as_str())
            .collect::<Vec<_>>()
            .join(" · "),
        Node::List { items } => items
            .iter()
            .map(|item| format!("- {item}"))
            .collect::<Vec<_>>()
            .join("\n"),
    }
}

/// Detect quantitative / numeric cells so Table columns & cells apply tabular numerals.
pub fn is_numeric_cell(text: &str) -> bool {
    let trimmed = text.trim();
    if trimmed.is_empty() || trimmed.len() > 28 {
        return false;
    }
    let Some(first) = trimmed.chars().next() else {
        return false;
    };
    let starts_numeric = first.is_ascii_digit()
        || matches!(first, '+' | '-' | '~' | '≈' | '<' | '>' | '$' | '€' | '£');
    if !starts_numeric {
        return false;
    }
    let has_digit = trimmed.chars().any(|ch| ch.is_ascii_digit());
    let word_count = trimmed.split_whitespace().count();
    has_digit && word_count <= 3
}

// ---------------------------------------------------------------------------
// Studio Glossy theme color derivation (zero magic hexes!)
// ---------------------------------------------------------------------------

fn tone_accent_rgb(tone: Tone, dark: bool) -> Rgb {
    match (tone, dark) {
        (Tone::Default, false) => mix_rgb(INK, PAPER, 0.48),
        (Tone::Default, true) => mix_rgb(PAPER, INK_2, 0.34),
        (Tone::Accent, false) => VIOLET,
        (Tone::Accent, true) => mix_rgb(CYAN, VIOLET, 0.48),
        (Tone::Ok, _) => LIME,
        (Tone::Warn, false) => mix_rgb(YELLOW, ORANGE, 0.35),
        (Tone::Warn, true) => YELLOW,
        (Tone::Error, _) => PINK,
        (Tone::Info, _) => CYAN,
    }
}

fn tone_bar_gradient(tone: Tone) -> (Rgb, Rgb) {
    match tone {
        Tone::Default => (VIOLET, CYAN),
        Tone::Accent => (CYAN, VIOLET),
        Tone::Ok => (LIME, CYAN),
        Tone::Warn => (YELLOW, ORANGE),
        Tone::Error => (PINK, ORANGE),
        Tone::Info => (CYAN, mix_rgb(CYAN, VIOLET, 0.32)),
    }
}

/// High-contrast WCAG AA foreground RGB pair `(light, dark)` for each tone.
fn tone_foreground_rgb(tone: Tone) -> (Rgb, Rgb) {
    match tone {
        Tone::Default => (mix_rgb(INK, PAPER, 0.16), mix_rgb(PAPER, INK_2, 0.08)),
        Tone::Accent => (mix_rgb(VIOLET, INK, 0.36), mix_rgb(CYAN, PAPER, 0.28)),
        Tone::Ok => (mix_rgb(LIME, INK, 0.42), mix_rgb(LIME, PAPER, 0.26)),
        Tone::Warn => (mix_rgb(ORANGE, INK, 0.46), mix_rgb(YELLOW, PAPER, 0.30)),
        Tone::Error => (mix_rgb(PINK, INK, 0.36), mix_rgb(PINK, PAPER, 0.28)),
        Tone::Info => (mix_rgb(CYAN, INK, 0.44), mix_rgb(CYAN, PAPER, 0.30)),
    }
}

fn tone_text_color(tone: Tone) -> Retained<NSColor> {
    match tone {
        Tone::Default => NSColor::labelColor(),
        Tone::Accent => link_color(),
        Tone::Ok => status_ok_color(),
        Tone::Error => status_error_color(),
        Tone::Warn | Tone::Info => {
            let (light, dark) = tone_foreground_rgb(tone);
            dynamic_color(light, dark, 1.0)
        }
    }
}

fn tabular_font(size: f64, bold: bool) -> Retained<NSFont> {
    let weight = if bold {
        unsafe { NSFontWeightSemibold }
    } else {
        unsafe { NSFontWeightRegular }
    };
    NSFont::monospacedDigitSystemFontOfSize_weight(size, weight)
}

fn tabular_medium_font(size: f64) -> Retained<NSFont> {
    NSFont::monospacedDigitSystemFontOfSize_weight(size, unsafe { NSFontWeightMedium })
}

// ---------------------------------------------------------------------------
// Custom Native AppKit Studio Glossy Views
// ---------------------------------------------------------------------------

struct SurfacePaint {
    radius: f64,
    tone: Tone,
    top_accent: bool,
}

define_class!(
    #[unsafe(super(NSView, NSResponder, objc2_foundation::NSObject))]
    #[thread_kind = MainThreadOnly]
    #[ivars = RefCell<SurfacePaint>]
    struct OpenUISurfaceView;

    impl OpenUISurfaceView {
        #[unsafe(method(isFlipped))]
        fn flipped(&self) -> bool { true }

        #[unsafe(method(viewDidChangeEffectiveAppearance))]
        fn appearance_changed(&self) {
            self.setNeedsDisplay(true);
        }

        #[unsafe(method(viewDidChangeBackingProperties))]
        fn backing_changed(&self) {
            self.setNeedsDisplay(true);
        }

        #[unsafe(method(drawRect:))]
        fn draw_rect(&self, _: NSRect) {
            let paint = self.ivars().borrow();
            draw_openui_surface(self, &paint);
        }
    }
);

impl OpenUISurfaceView {
    fn new(radius: f64, tone: Tone, top_accent: bool, mtm: MainThreadMarker) -> Retained<Self> {
        let state = RefCell::new(SurfacePaint {
            radius,
            tone,
            top_accent,
        });
        unsafe { msg_send![super(Self::alloc(mtm).set_ivars(state)), initWithFrame: NSRect::ZERO] }
    }
}

fn draw_openui_surface(view: &NSView, paint: &SurfacePaint) {
    let bounds = view.bounds();
    if bounds.size.width <= 2.0 || bounds.size.height <= 2.0 {
        return;
    }
    NSGraphicsContext::saveGraphicsState_class();
    let dark = is_dark(view);
    let flat = reduce_transparency();
    let contrast = increase_contrast();
    let white = Rgb(1.0, 1.0, 1.0);
    let r = paint
        .radius
        .min(bounds.size.width / 2.0)
        .min(bounds.size.height / 2.0);
    let card_rect = rect(
        bounds.origin.x + 0.5,
        bounds.origin.y + 0.5,
        (bounds.size.width - 1.0).max(0.0),
        (bounds.size.height - 1.0).max(0.0),
    );
    let path = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(card_rect, r, r);

    NSGraphicsContext::saveGraphicsState_class();
    path.addClip();
    let accent = tone_accent_rgb(paint.tone, dark);
    let base = if dark {
        let neutral = mix_rgb(INK_2, PAPER, 0.088);
        if paint.tone == Tone::Default {
            neutral
        } else {
            mix_rgb(neutral, accent, 0.09)
        }
    } else {
        let neutral = mix_rgb(PAPER, INK, 0.022);
        if paint.tone == Tone::Default {
            neutral
        } else {
            mix_rgb(neutral, accent, 0.055)
        }
    };
    themed(base, if flat { 0.995 } else { 0.96 }).setFill();
    path.fill();

    if !flat {
        if paint.tone != Tone::Default
            && let Some(tint) = gradient(&[
                (accent, if dark { 0.11 } else { 0.065 }),
                (accent, 0.0),
            ])
        {
            tint.drawInBezierPath_angle(&path, 90.0);
        }
        draw_gloss_lacquer(card_rect, r, 1.0, dark, -0.02);
    }

    if paint.top_accent && paint.tone != Tone::Default {
        let bar_rect = rect(card_rect.origin.x, card_rect.origin.y, card_rect.size.width, 2.5);
        let (c0, c1) = tone_bar_gradient(paint.tone);
        if let Some(grad) = gradient(&[(c0, if dark { 0.92 } else { 0.85 }), (c1, if dark { 0.88 } else { 0.80 })]) {
            grad.drawInRect_angle(bar_rect, 0.0);
        } else {
            themed(accent, 0.85).setFill();
            NSBezierPath::bezierPathWithRect(bar_rect).fill();
        }
    }
    NSGraphicsContext::restoreGraphicsState_class();

    // Crisp 1 pt hairline border (thickened for Increase Contrast accessibility).
    path.setLineWidth(if contrast { 1.6 } else { 1.0 });
    let border = if contrast {
        themed(if dark { PAPER } else { INK }, 0.65)
    } else if paint.tone != Tone::Default {
        themed(accent, if dark { 0.34 } else { 0.28 })
    } else if dark {
        themed(white, 0.13)
    } else {
        themed(mix_rgb(INK, PAPER, 0.45), 0.22)
    };
    border.setStroke();
    path.stroke();
    NSGraphicsContext::restoreGraphicsState_class();
}

define_class!(
    #[unsafe(super(NSView, NSResponder, objc2_foundation::NSObject))]
    #[thread_kind = MainThreadOnly]
    #[ivars = RefCell<Tone>]
    struct OpenUICalloutView;

    impl OpenUICalloutView {
        #[unsafe(method(isFlipped))]
        fn flipped(&self) -> bool { true }

        #[unsafe(method(viewDidChangeEffectiveAppearance))]
        fn appearance_changed(&self) {
            self.setNeedsDisplay(true);
        }

        #[unsafe(method(viewDidChangeBackingProperties))]
        fn backing_changed(&self) {
            self.setNeedsDisplay(true);
        }

        #[unsafe(method(drawRect:))]
        fn draw_rect(&self, _: NSRect) {
            let tone = *self.ivars().borrow();
            draw_openui_callout(self, tone);
        }
    }
);

impl OpenUICalloutView {
    fn new(tone: Tone, mtm: MainThreadMarker) -> Retained<Self> {
        unsafe {
            msg_send![super(Self::alloc(mtm).set_ivars(RefCell::new(tone))), initWithFrame: NSRect::ZERO]
        }
    }
}

fn draw_openui_callout(view: &NSView, tone: Tone) {
    let bounds = view.bounds();
    if bounds.size.width <= 4.0 || bounds.size.height <= 4.0 {
        return;
    }
    NSGraphicsContext::saveGraphicsState_class();
    let dark = is_dark(view);
    let flat = reduce_transparency();
    let contrast = increase_contrast();
    let r = TILE_RADIUS.min(bounds.size.height / 2.0);
    let card_rect = rect(
        bounds.origin.x + 0.5,
        bounds.origin.y + 0.5,
        (bounds.size.width - 1.0).max(0.0),
        (bounds.size.height - 1.0).max(0.0),
    );
    let path = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(card_rect, r, r);
    let accent = tone_accent_rgb(tone, dark);

    NSGraphicsContext::saveGraphicsState_class();
    path.addClip();
    let base = if dark {
        mix_rgb(INK_2, accent, 0.14)
    } else {
        mix_rgb(PAPER, accent, 0.085)
    };
    themed(base, if flat { 0.995 } else { 0.96 }).setFill();
    path.fill();
    if !flat {
        draw_gloss_lacquer(card_rect, r, 1.0, dark, -0.03);
    }
    // 3.5 pt left tone accent bar cleanly clipped to the rounded surface.
    let bar = rect(card_rect.origin.x, card_rect.origin.y, CALLOUT_ACCENT_W, card_rect.size.height);
    let (c0, c1) = tone_bar_gradient(tone);
    if let Some(grad) = gradient(&[(c0, 0.96), (c1, 0.92)]) {
        grad.drawInRect_angle(bar, 90.0);
    } else {
        themed(accent, 0.95).setFill();
        NSBezierPath::bezierPathWithRect(bar).fill();
    }
    NSGraphicsContext::restoreGraphicsState_class();

    path.setLineWidth(if contrast { 1.6 } else { 1.0 });
    themed(
        accent,
        if contrast {
            0.78
        } else if dark {
            0.34
        } else {
            0.26
        },
    )
    .setStroke();
    path.stroke();
    NSGraphicsContext::restoreGraphicsState_class();
}

struct BarTrackPaint {
    fraction: f64,
    tone: Tone,
}

define_class!(
    #[unsafe(super(NSView, NSResponder, objc2_foundation::NSObject))]
    #[thread_kind = MainThreadOnly]
    #[ivars = RefCell<BarTrackPaint>]
    struct OpenUIBarTrackView;

    impl OpenUIBarTrackView {
        #[unsafe(method(isFlipped))]
        fn flipped(&self) -> bool { true }

        #[unsafe(method(viewDidChangeEffectiveAppearance))]
        fn appearance_changed(&self) {
            self.setNeedsDisplay(true);
        }

        #[unsafe(method(viewDidChangeBackingProperties))]
        fn backing_changed(&self) {
            self.setNeedsDisplay(true);
        }

        #[unsafe(method(drawRect:))]
        fn draw_rect(&self, _: NSRect) {
            let paint = self.ivars().borrow();
            draw_openui_bar_track(self, paint.fraction, paint.tone);
        }
    }
);

impl OpenUIBarTrackView {
    fn new(fraction: f64, tone: Tone, mtm: MainThreadMarker) -> Retained<Self> {
        let state = RefCell::new(BarTrackPaint {
            fraction: fraction.clamp(0.0, 1.0),
            tone,
        });
        unsafe { msg_send![super(Self::alloc(mtm).set_ivars(state)), initWithFrame: NSRect::ZERO] }
    }
}

fn draw_openui_bar_track(view: &NSView, fraction: f64, tone: Tone) {
    let bounds = view.bounds();
    let w = bounds.size.width;
    let h = bounds.size.height;
    if w <= 4.0 || h <= 2.0 {
        return;
    }
    NSGraphicsContext::saveGraphicsState_class();
    let dark = is_dark(view);
    let flat = reduce_transparency();
    let white = Rgb(1.0, 1.0, 1.0);
    let r = h / 2.0;

    // 1. Subtle recessed track.
    let track = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(bounds, r, r);
    themed(
        if dark { INK } else { mix_rgb(INK, PAPER, 0.45) },
        if dark { 0.52 } else { 0.13 },
    )
    .setFill();
    track.fill();
    if !flat {
        track.setLineWidth(0.75);
        themed(
            if dark { white } else { INK },
            if dark { 0.10 } else { 0.08 },
        )
        .setStroke();
        track.stroke();
    }

    // 2. Proportional Studio Glossy tone bar.
    let share = fraction.clamp(0.0, 1.0);
    if share > 0.0 {
        let fill_w = (w * share).clamp(h.max(6.0).min(w), w);
        let fill_rect = rect(bounds.origin.x, bounds.origin.y, fill_w, h);
        let fill_path = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(fill_rect, r, r);
        NSGraphicsContext::saveGraphicsState_class();
        fill_path.addClip();
        let (c0, c1) = tone_bar_gradient(tone);
        if let Some(grad) = gradient(&[(c0, 0.96), (c1, 0.94)]) {
            grad.drawInRect_angle(fill_rect, 0.0);
        } else {
            themed(c0, 0.95).setFill();
            fill_path.fill();
        }
        if !flat {
            if let Some(gloss) = gradient(&[(white, 0.42), (white, 0.0)]) {
                gloss.drawInRect_angle(
                    rect(fill_rect.origin.x, fill_rect.origin.y, fill_w, (h * 0.52).max(2.0)),
                    90.0,
                );
            }
            if fill_w > h + 4.0 {
                let streak = NSBezierPath::bezierPath();
                streak.moveToPoint(NSPoint::new(fill_rect.origin.x + r, fill_rect.origin.y + 1.2));
                streak.lineToPoint(NSPoint::new(
                    fill_rect.origin.x + fill_w - r,
                    fill_rect.origin.y + 1.2,
                ));
                streak.setLineWidth(0.75);
                themed(white, 0.55).setStroke();
                streak.stroke();
            }
        }
        NSGraphicsContext::restoreGraphicsState_class();
    }

    NSGraphicsContext::restoreGraphicsState_class();
}

define_class!(
    #[unsafe(super(NSView, NSResponder, objc2_foundation::NSObject))]
    #[thread_kind = MainThreadOnly]
    #[ivars = RefCell<Tone>]
    struct OpenUIBadgeView;

    impl OpenUIBadgeView {
        #[unsafe(method(isFlipped))]
        fn flipped(&self) -> bool { true }

        #[unsafe(method(viewDidChangeEffectiveAppearance))]
        fn appearance_changed(&self) {
            self.setNeedsDisplay(true);
        }

        #[unsafe(method(viewDidChangeBackingProperties))]
        fn backing_changed(&self) {
            self.setNeedsDisplay(true);
        }

        #[unsafe(method(drawRect:))]
        fn draw_rect(&self, _: NSRect) {
            let tone = *self.ivars().borrow();
            draw_openui_badge(self, tone);
        }
    }
);

impl OpenUIBadgeView {
    fn new(tone: Tone, mtm: MainThreadMarker) -> Retained<Self> {
        unsafe {
            msg_send![super(Self::alloc(mtm).set_ivars(RefCell::new(tone))), initWithFrame: NSRect::ZERO]
        }
    }
}

fn draw_openui_badge(view: &NSView, tone: Tone) {
    let bounds = view.bounds();
    if bounds.size.width <= 4.0 || bounds.size.height <= 4.0 {
        return;
    }
    NSGraphicsContext::saveGraphicsState_class();
    let dark = is_dark(view);
    let contrast = increase_contrast();
    let pill_rect = rect(
        bounds.origin.x + 0.5,
        bounds.origin.y + 0.5,
        (bounds.size.width - 1.0).max(0.0),
        (bounds.size.height - 1.0).max(0.0),
    );
    let r = pill_rect.size.height / 2.0;
    let path = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(pill_rect, r, r);
    let accent = tone_accent_rgb(tone, dark);
    let fill = if dark {
        mix_rgb(INK_2, accent, if tone == Tone::Default { 0.16 } else { 0.22 })
    } else {
        mix_rgb(PAPER, accent, if tone == Tone::Default { 0.08 } else { 0.12 })
    };
    themed(fill, 0.98).setFill();
    path.fill();
    path.setLineWidth(if contrast { 1.4 } else { 1.0 });
    themed(
        accent,
        if contrast {
            0.78
        } else if dark {
            0.40
        } else {
            0.30
        },
    )
    .setStroke();
    path.stroke();
    NSGraphicsContext::restoreGraphicsState_class();
}

#[derive(Default)]
struct TablePaintMetrics {
    header_height: f64,
    separator_ys: Vec<f64>,
}

define_class!(
    #[unsafe(super(NSView, NSResponder, objc2_foundation::NSObject))]
    #[thread_kind = MainThreadOnly]
    #[ivars = RefCell<TablePaintMetrics>]
    struct OpenUITableSurfaceView;

    impl OpenUITableSurfaceView {
        #[unsafe(method(isFlipped))]
        fn flipped(&self) -> bool { true }

        #[unsafe(method(viewDidChangeEffectiveAppearance))]
        fn appearance_changed(&self) {
            self.setNeedsDisplay(true);
        }

        #[unsafe(method(viewDidChangeBackingProperties))]
        fn backing_changed(&self) {
            self.setNeedsDisplay(true);
        }

        #[unsafe(method(drawRect:))]
        fn draw_rect(&self, _: NSRect) {
            let metrics = self.ivars().borrow();
            draw_openui_table_surface(self, &metrics);
        }
    }
);

impl OpenUITableSurfaceView {
    fn new(mtm: MainThreadMarker) -> Retained<Self> {
        unsafe {
            msg_send![
                super(Self::alloc(mtm).set_ivars(RefCell::new(TablePaintMetrics::default()))),
                initWithFrame: NSRect::ZERO
            ]
        }
    }

    fn set_metrics(&self, header_height: f64, separator_ys: Vec<f64>) {
        let mut state = self.ivars().borrow_mut();
        state.header_height = header_height;
        state.separator_ys = separator_ys;
        drop(state);
        self.setNeedsDisplay(true);
    }
}

fn draw_openui_table_surface(view: &NSView, metrics: &TablePaintMetrics) {
    let bounds = view.bounds();
    if bounds.size.width <= 4.0 || bounds.size.height <= 4.0 {
        return;
    }
    NSGraphicsContext::saveGraphicsState_class();
    let dark = is_dark(view);
    let flat = reduce_transparency();
    let contrast = increase_contrast();
    let white = Rgb(1.0, 1.0, 1.0);
    let r = CARD_RADIUS
        .min(bounds.size.width / 2.0)
        .min(bounds.size.height / 2.0);
    let card_rect = rect(
        bounds.origin.x + 0.5,
        bounds.origin.y + 0.5,
        (bounds.size.width - 1.0).max(0.0),
        (bounds.size.height - 1.0).max(0.0),
    );
    let path = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(card_rect, r, r);

    NSGraphicsContext::saveGraphicsState_class();
    path.addClip();
    let base = if dark {
        mix_rgb(INK_2, PAPER, 0.082)
    } else {
        mix_rgb(PAPER, INK, 0.018)
    };
    themed(base, if flat { 0.995 } else { 0.97 }).setFill();
    path.fill();

    // IBM Carbon compact header band shading.
    if metrics.header_height > 0.0 {
        let hdr_rect = rect(
            card_rect.origin.x,
            card_rect.origin.y,
            card_rect.size.width,
            metrics.header_height,
        );
        let hdr_fill = if dark {
            themed(white, 0.055)
        } else {
            themed(INK, 0.042)
        };
        hdr_fill.setFill();
        NSBezierPath::bezierPathWithRect(hdr_rect).fill();
    }

    // Crisp 1 pt horizontal row separators.
    let sep_color = if contrast {
        themed(if dark { PAPER } else { INK }, 0.45)
    } else if dark {
        themed(white, 0.12)
    } else {
        themed(INK, 0.10)
    };
    sep_color.setStroke();
    for (idx, &y) in metrics.separator_ys.iter().enumerate() {
        let line = NSBezierPath::bezierPath();
        let inset = if idx == 0 { 0.0 } else { SPACE_MD };
        line.moveToPoint(NSPoint::new(card_rect.origin.x + inset, y.floor() + 0.5));
        line.lineToPoint(NSPoint::new(
            card_rect.origin.x + card_rect.size.width - inset,
            y.floor() + 0.5,
        ));
        line.setLineWidth(if idx == 0 { 1.0 } else { 0.75 });
        line.stroke();
    }
    NSGraphicsContext::restoreGraphicsState_class();

    path.setLineWidth(if contrast { 1.6 } else { 1.0 });
    let border = if contrast {
        themed(if dark { PAPER } else { INK }, 0.65)
    } else if dark {
        themed(white, 0.14)
    } else {
        themed(mix_rgb(INK, PAPER, 0.45), 0.22)
    };
    border.setStroke();
    path.stroke();
    NSGraphicsContext::restoreGraphicsState_class();
}

// ---------------------------------------------------------------------------
// Subtle Studio Glossy OpenUI Copy Action Button (zero idle timers)
// ---------------------------------------------------------------------------

const COPY_BTN_HEIGHT: f64 = 20.0;
const COPY_REST_ALPHA: f64 = 0.86;
const TABLE_FOOTER_HEIGHT: f64 = 28.0;

struct OpenUICopyState {
    payload: String,
    hovered: Cell<bool>,
    copied: Cell<bool>,
}

define_class!(
    #[unsafe(super(NSButton, NSControl, NSView, NSResponder, objc2_foundation::NSObject))]
    #[thread_kind = MainThreadOnly]
    #[ivars = RefCell<OpenUICopyState>]
    struct OpenUICopyButton;

    impl OpenUICopyButton {
        #[unsafe(method(drawRect:))]
        fn draw_rect(&self, _: NSRect) {
            draw_openui_copy_button(self);
        }

        #[unsafe(method(performOpenUICopy:))]
        fn perform_copy(&self, _: &AnyObject) {
            let payload = self.ivars().borrow().payload.clone();
            let board = NSPasteboard::generalPasteboard();
            board.clearContents();
            let ok = board.setString_forType(&string(&payload), unsafe { NSPasteboardTypeString });
            if ok {
                self.ivars().borrow().copied.set(true);
                let check = NSImage::imageWithSystemSymbolName_accessibilityDescription(
                    &string("checkmark"),
                    Some(&string("Copied")),
                );
                self.setTitle(&string("Copied"));
                self.setImage(check.as_deref());
                self.setContentTintColor(Some(&status_ok_color()));
                self.setAlphaValue(1.0);
                NSView::setNeedsDisplay(self, true);
                unsafe {
                    let _: () = msg_send![
                        self,
                        performSelector: sel!(restoreOpenUICopy),
                        withObject: Option::<&AnyObject>::None,
                        afterDelay: 1.4_f64
                    ];
                }
            }
            crate::with_app(|app| {
                app.transient_feedback(if ok {
                    "Copied to clipboard."
                } else {
                    "Clipboard unavailable."
                });
            });
        }

        #[unsafe(method(restoreOpenUICopy))]
        fn restore_copy(&self) {
            let hovered = {
                let state = self.ivars().borrow();
                state.copied.set(false);
                state.hovered.get()
            };
            let icon = NSImage::imageWithSystemSymbolName_accessibilityDescription(
                &string("doc.on.doc"),
                Some(&string("Copy")),
            );
            self.setTitle(&string("Copy"));
            self.setImage(icon.as_deref());
            self.setContentTintColor(Some(&dynamic_color(
                mix_rgb(INK, PAPER, 0.24),
                mix_rgb(PAPER, INK_2, 0.18),
                1.0,
            )));
            self.setAlphaValue(if hovered { 1.0 } else { COPY_REST_ALPHA });
            NSView::setNeedsDisplay(self, true);
        }

        #[unsafe(method(mouseEntered:))]
        fn mouse_entered(&self, _: &AnyObject) {
            self.ivars().borrow().hovered.set(true);
            if !reduce_motion() {
                glide_alpha(self, 1.0);
            } else {
                self.setAlphaValue(1.0);
            }
            NSView::setNeedsDisplay(self, true);
        }

        #[unsafe(method(mouseExited:))]
        fn mouse_exited(&self, _: &AnyObject) {
            let copied = {
                let state = self.ivars().borrow();
                state.hovered.set(false);
                state.copied.get()
            };
            if !copied {
                if !reduce_motion() {
                    glide_alpha(self, COPY_REST_ALPHA);
                } else {
                    self.setAlphaValue(COPY_REST_ALPHA);
                }
            }
            NSView::setNeedsDisplay(self, true);
        }

        #[unsafe(method(viewDidChangeEffectiveAppearance))]
        fn appearance_changed(&self) {
            NSView::setNeedsDisplay(self, true);
        }
    }
);

impl OpenUICopyButton {
    fn new(payload: String, hint: &str, mtm: MainThreadMarker) -> Retained<Self> {
        let state = RefCell::new(OpenUICopyState {
            payload,
            hovered: Cell::new(false),
            copied: Cell::new(false),
        });
        let btn: Retained<Self> = unsafe {
            msg_send![
                super(Self::alloc(mtm).set_ivars(state)),
                initWithFrame: rect(0.0, 0.0, 60.0, COPY_BTN_HEIGHT)
            ]
        };
        btn.setBordered(false);
        btn.setTitle(&string("Copy"));
        btn.setFont(Some(&NSFont::systemFontOfSize_weight(10.5, unsafe {
            NSFontWeightMedium
        })));
        btn.setImagePosition(NSCellImagePosition::ImageLeading);
        let icon = NSImage::imageWithSystemSymbolName_accessibilityDescription(
            &string("doc.on.doc"),
            Some(&string("Copy")),
        )
        .map(|img| {
            let cfg = NSImageSymbolConfiguration::configurationWithPointSize_weight_scale(
                10.5,
                unsafe { NSFontWeightMedium },
                NSImageSymbolScale::Small,
            );
            img.imageWithSymbolConfiguration(&cfg).unwrap_or(img)
        });
        btn.setImage(icon.as_deref());
        btn.setContentTintColor(Some(&dynamic_color(
            mix_rgb(INK, PAPER, 0.24),
            mix_rgb(PAPER, INK_2, 0.18),
            1.0,
        )));
        btn.setToolTip(Some(&string(hint)));
        description(&btn, hint);
        btn.setAlphaValue(COPY_REST_ALPHA);
        attach_hover_tracking(&btn);
        unsafe {
            btn.setTarget(Some(btn.as_ref()));
            btn.setAction(Some(sel!(performOpenUICopy:)));
        }
        btn
    }

    fn desired_width(&self) -> f64 {
        // Reserve enough horizontal space for "Copied" so the button never clips on feedback.
        (self.fittingSize().width.ceil() + 14.0).max(62.0)
    }
}

fn draw_openui_copy_button(btn: &OpenUICopyButton) {
    let bounds = btn.bounds();
    if bounds.size.width <= 4.0 || bounds.size.height <= 4.0 {
        return;
    }
    let (hovered, copied) = {
        let state = btn.ivars().borrow();
        (state.hovered.get(), state.copied.get())
    };
    let dark = is_dark(btn);
    let contrast = increase_contrast();
    let white = Rgb(1.0, 1.0, 1.0);
    let pill = rect(
        bounds.origin.x + 0.5,
        bounds.origin.y + 0.5,
        (bounds.size.width - 1.0).max(0.0),
        (bounds.size.height - 1.0).max(0.0),
    );
    let r = pill.size.height / 2.0;
    let path = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(pill, r, r);

    NSGraphicsContext::saveGraphicsState_class();
    if copied {
        let fill = if dark {
            mix_rgb(INK_2, LIME, 0.24)
        } else {
            mix_rgb(PAPER, LIME, 0.14)
        };
        themed(fill, 0.96).setFill();
        path.fill();
        path.setLineWidth(1.0);
        themed(LIME, if dark { 0.52 } else { 0.44 }).setStroke();
        path.stroke();
    } else if hovered || btn.isHighlighted() {
        let fill = if dark {
            themed(white, if btn.isHighlighted() { 0.14 } else { 0.09 })
        } else {
            themed(INK, if btn.isHighlighted() { 0.10 } else { 0.06 })
        };
        fill.setFill();
        path.fill();
        path.setLineWidth(if contrast { 1.3 } else { 0.85 });
        themed(
            if dark { white } else { INK },
            if contrast { 0.65 } else if dark { 0.22 } else { 0.16 },
        )
        .setStroke();
        path.stroke();
    } else {
        let fill = if dark {
            themed(white, 0.04)
        } else {
            themed(INK, 0.025)
        };
        fill.setFill();
        path.fill();
        path.setLineWidth(if contrast { 1.2 } else { 0.75 });
        themed(
            if dark { white } else { INK },
            if contrast { 0.50 } else if dark { 0.12 } else { 0.10 },
        )
        .setStroke();
        path.stroke();
    }
    NSGraphicsContext::restoreGraphicsState_class();

    if let Some(cell) = btn.cell() {
        cell.drawInteriorWithFrame_inView(bounds, btn);
    }
}

// ---------------------------------------------------------------------------
// Native AppKit Node Tree & Responsive Layout
// ---------------------------------------------------------------------------

enum NodeView {
    Stack {
        container: Retained<Canvas>,
        children: Vec<NodeView>,
        gap: f64,
    },
    Card {
        surface: Retained<OpenUISurfaceView>,
        title: Retained<NSTextField>,
        subtitle: Option<Retained<NSTextField>>,
        copy: Retained<OpenUICopyButton>,
        children: Vec<NodeView>,
    },
    MetricRow {
        container: Retained<Canvas>,
        tiles: Vec<MetricTileView>,
        copy: Retained<OpenUICopyButton>,
    },
    Table {
        surface: Retained<OpenUITableSurfaceView>,
        headers: Vec<Retained<NSTextField>>,
        rows: Vec<Vec<Retained<NSTextField>>>,
        footer_caption: Retained<NSTextField>,
        copy: Retained<OpenUICopyButton>,
        col_weights: Vec<f64>,
        numeric_cols: Vec<bool>,
    },
    BarChart {
        surface: Retained<OpenUISurfaceView>,
        title: Retained<NSTextField>,
        copy: Retained<OpenUICopyButton>,
        rows: Vec<BarRowView>,
    },
    Callout {
        surface: Retained<OpenUICalloutView>,
        title: Retained<NSTextField>,
        body: Retained<NSTextField>,
    },
    BadgeRow {
        container: Retained<Canvas>,
        badges: Vec<BadgePillView>,
    },
    List {
        container: Retained<Canvas>,
        rows: Vec<(Retained<NSTextField>, Retained<NSTextField>)>,
    },
}

struct MetricTileView {
    surface: Retained<OpenUISurfaceView>,
    label: Retained<NSTextField>,
    value: Retained<NSTextField>,
    delta: Option<Retained<NSTextField>>,
}

struct BarRowView {
    label: Retained<NSTextField>,
    value: Retained<NSTextField>,
    track: Retained<OpenUIBarTrackView>,
}

struct BadgePillView {
    surface: Retained<OpenUIBadgeView>,
    label: Retained<NSTextField>,
    natural_width: f64,
}

impl NodeView {
    fn root_view(&self) -> &NSView {
        match self {
            Self::Stack { container, .. }
            | Self::MetricRow { container, .. }
            | Self::BadgeRow { container, .. }
            | Self::List { container, .. } => container.as_ref(),
            Self::Card { surface, .. } | Self::BarChart { surface, .. } => surface.as_ref(),
            Self::Table { surface, .. } => surface.as_ref(),
            Self::Callout { surface, .. } => surface.as_ref(),
        }
    }

    fn build(node: &Node, top_level: bool, mtm: MainThreadMarker) -> Self {
        match node {
            Node::Stack { children } => {
                let container = Canvas::new(NSRect::ZERO, mtm);
                let mut child_views = Vec::with_capacity(children.len());
                for child in children {
                    let view = Self::build(child, false, mtm);
                    container.addSubview(view.root_view());
                    child_views.push(view);
                }
                Self::Stack {
                    container,
                    children: child_views,
                    gap: if top_level { SPACE_MD } else { SPACE_SM },
                }
            }
            Node::Card {
                title,
                subtitle,
                children,
            } => {
                let surface = OpenUISurfaceView::new(CARD_RADIUS, Tone::Default, false, mtm);
                description(&surface, title);
                let title_field = wrapping_text(title, 13.0, mtm);
                let title_font =
                    NSFont::systemFontOfSize_weight(13.0, unsafe { NSFontWeightSemibold });
                title_field.setFont(Some(&title_font));
                title_field.setTextColor(Some(&NSColor::labelColor()));
                surface.addSubview(&title_field);

                let subtitle_field = subtitle.as_deref().map(|sub| {
                    let field = wrapping_text(sub, 11.5, mtm);
                    field.setTextColor(Some(&NSColor::secondaryLabelColor()));
                    surface.addSubview(&field);
                    field
                });

                let mut child_views = Vec::with_capacity(children.len());
                for child in children {
                    let view = Self::build(child, false, mtm);
                    surface.addSubview(view.root_view());
                    child_views.push(view);
                }
                let copy = OpenUICopyButton::new(
                    format_node_copy_text(node),
                    "Copy card as Markdown",
                    mtm,
                );
                surface.addSubview(&copy);
                Self::Card {
                    surface,
                    title: title_field,
                    subtitle: subtitle_field,
                    copy,
                    children: child_views,
                }
            }
            Node::MetricRow { items } => {
                let container = Canvas::new(NSRect::ZERO, mtm);
                let mut tiles = Vec::with_capacity(items.len());
                for item in items {
                    let surface = OpenUISurfaceView::new(
                        TILE_RADIUS,
                        item.tone,
                        item.tone != Tone::Default,
                        mtm,
                    );
                    description(&surface, &format!("{}: {}", item.label, item.value));

                    let lbl = wrapping_text(&item.label, 11.0, mtm);
                    let lbl_font =
                        NSFont::systemFontOfSize_weight(11.0, unsafe { NSFontWeightMedium });
                    lbl.setFont(Some(&lbl_font));
                    lbl.setTextColor(Some(&NSColor::secondaryLabelColor()));
                    lbl.setToolTip(Some(&string(&item.label)));
                    surface.addSubview(&lbl);

                    let val = label(&item.value, 17.0, true, mtm);
                    val.setFont(Some(&tabular_font(17.0, true)));
                    val.setTextColor(Some(&NSColor::labelColor()));
                    val.setSelectable(true);
                    val.setToolTip(Some(&string(&item.value)));
                    surface.addSubview(&val);

                    let delta = item.delta.as_deref().map(|d| {
                        let field = label(d, 11.0, false, mtm);
                        field.setFont(Some(&tabular_medium_font(11.0)));
                        field.setTextColor(Some(&tone_text_color(item.tone)));
                        field.setSelectable(true);
                        field.setToolTip(Some(&string(d)));
                        surface.addSubview(&field);
                        field
                    });

                    container.addSubview(&surface);
                    tiles.push(MetricTileView {
                        surface,
                        label: lbl,
                        value: val,
                        delta,
                    });
                }
                let copy = OpenUICopyButton::new(
                    format_metrics_markdown(items),
                    "Copy metrics as Markdown",
                    mtm,
                );
                container.addSubview(&copy);
                Self::MetricRow {
                    container,
                    tiles,
                    copy,
                }
            }
            Node::Table { columns, rows } => {
                let surface = OpenUITableSurfaceView::new(mtm);
                description(&surface, "Structured table");
                let ncols = columns.len();
                let mut numeric_cols = vec![false; ncols];
                for (col, is_numeric) in numeric_cols.iter_mut().enumerate() {
                    let mut saw_any = false;
                    let mut all_numeric = true;
                    for row in rows {
                        let cell = row.get(col).map(String::as_str).unwrap_or("").trim();
                        if !cell.is_empty() {
                            saw_any = true;
                            if !is_numeric_cell(cell) {
                                all_numeric = false;
                                break;
                            }
                        }
                    }
                    *is_numeric = saw_any && all_numeric;
                }

                // Estimate column natural width weights for balanced IBM Carbon spacing.
                let mut col_weights = vec![0.0_f64; ncols];
                let mut headers = Vec::with_capacity(ncols);
                for (col, title) in columns.iter().enumerate() {
                    let field = wrapping_text(title, 11.0, mtm);
                    let font = NSFont::systemFontOfSize_weight(11.0, unsafe { NSFontWeightSemibold });
                    field.setFont(Some(&font));
                    field.setTextColor(Some(&NSColor::secondaryLabelColor()));
                    if numeric_cols[col] {
                        field.setAlignment(NSTextAlignment::Right);
                    }
                    col_weights[col] = col_weights[col].max(title.chars().count() as f64 * 7.2 + 8.0);
                    surface.addSubview(&field);
                    headers.push(field);
                }

                let mut row_views = Vec::with_capacity(rows.len());
                for row in rows {
                    let mut cells = Vec::with_capacity(ncols);
                    for (col, text) in row.iter().take(ncols).enumerate() {
                        let field = wrapping_text(text, 12.0, mtm);
                        if is_numeric_cell(text) || numeric_cols[col] {
                            field.setFont(Some(&tabular_font(12.0, false)));
                        }
                        if numeric_cols[col] {
                            field.setAlignment(NSTextAlignment::Right);
                        }
                        field.setTextColor(Some(&NSColor::labelColor()));
                        let est = (text.chars().count().min(32) as f64) * 7.0 + 6.0;
                        col_weights[col] = col_weights[col].max(est);
                        surface.addSubview(&field);
                        cells.push(field);
                    }
                    row_views.push(cells);
                }

                let row_count = rows.len();
                let caption_text = if row_count == 1 {
                    "1 row · TSV".to_owned()
                } else {
                    format!("{row_count} rows · TSV")
                };
                let footer_caption = label(&caption_text, 10.5, false, mtm);
                footer_caption.setTextColor(Some(&NSColor::secondaryLabelColor()));
                tabular_digits(&footer_caption, 10.5);
                surface.addSubview(&footer_caption);

                let copy = OpenUICopyButton::new(
                    format_table_tsv(columns, rows),
                    "Copy table as TSV",
                    mtm,
                );
                surface.addSubview(&copy);

                Self::Table {
                    surface,
                    headers,
                    rows: row_views,
                    footer_caption,
                    copy,
                    col_weights,
                    numeric_cols,
                }
            }
            Node::BarChart { title, items } => {
                let surface = OpenUISurfaceView::new(CARD_RADIUS, Tone::Default, false, mtm);
                description(&surface, title);

                let title_field = wrapping_text(title, 13.0, mtm);
                let title_font =
                    NSFont::systemFontOfSize_weight(13.0, unsafe { NSFontWeightSemibold });
                title_field.setFont(Some(&title_font));
                title_field.setTextColor(Some(&NSColor::labelColor()));
                surface.addSubview(&title_field);

                let copy = OpenUICopyButton::new(
                    format_barchart_markdown(title, items),
                    "Copy chart data as TSV",
                    mtm,
                );
                surface.addSubview(&copy);

                let auto_max = items
                    .iter()
                    .map(|item| item.value.abs())
                    .fold(0.0_f64, f64::max)
                    .max(1.0);

                let mut bar_rows = Vec::with_capacity(items.len());
                for item in items {
                    let lbl = label(&item.label, 12.0, false, mtm);
                    let lbl_font =
                        NSFont::systemFontOfSize_weight(12.0, unsafe { NSFontWeightMedium });
                    lbl.setFont(Some(&lbl_font));
                    lbl.setTextColor(Some(&NSColor::labelColor()));
                    lbl.setToolTip(Some(&string(&item.label)));
                    surface.addSubview(&lbl);

                    let formatted = format_bar_value(item.value, item.unit.as_deref());
                    let val = label(&formatted, 11.5, true, mtm);
                    val.setFont(Some(&tabular_font(11.5, true)));
                    val.setAlignment(NSTextAlignment::Right);
                    val.setTextColor(Some(&tone_text_color(item.tone)));
                    val.setSelectable(true);
                    val.setToolTip(Some(&string(&formatted)));
                    surface.addSubview(&val);

                    let denom = item
                        .max
                        .filter(|m| *m > 0.0)
                        .unwrap_or(auto_max)
                        .max(1e-9);
                    let fraction = (item.value / denom).clamp(0.0, 1.0);
                    let track = OpenUIBarTrackView::new(fraction, item.tone, mtm);
                    description(&track, &format!("{}: {}", item.label, formatted));
                    surface.addSubview(&track);

                    bar_rows.push(BarRowView {
                        label: lbl,
                        value: val,
                        track,
                    });
                }

                Self::BarChart {
                    surface,
                    title: title_field,
                    copy,
                    rows: bar_rows,
                }
            }
            Node::Callout { title, text, tone } => {
                let surface = OpenUICalloutView::new(*tone, mtm);
                description(&surface, title);

                let title_field = wrapping_text(title, 12.5, mtm);
                let title_font =
                    NSFont::systemFontOfSize_weight(12.5, unsafe { NSFontWeightSemibold });
                title_field.setFont(Some(&title_font));
                title_field.setTextColor(Some(&tone_text_color(*tone)));
                surface.addSubview(&title_field);

                let body_field = wrapping_text(text, 12.5, mtm);
                body_field.setTextColor(Some(&NSColor::labelColor()));
                surface.addSubview(&body_field);

                Self::Callout {
                    surface,
                    title: title_field,
                    body: body_field,
                }
            }
            Node::BadgeRow { items } => {
                let container = Canvas::new(NSRect::ZERO, mtm);
                let mut badges = Vec::with_capacity(items.len());
                for item in items {
                    let surface = OpenUIBadgeView::new(item.tone, mtm);
                    description(&surface, &item.text);
                    let lbl = label(&item.text, 11.0, true, mtm);
                    lbl.setAlignment(NSTextAlignment::Center);
                    lbl.setTextColor(Some(&tone_text_color(item.tone)));
                    lbl.setToolTip(Some(&string(&item.text)));
                    let natural_width = (lbl.fittingSize().width.ceil() + 20.0).max(40.0);
                    surface.addSubview(&lbl);
                    container.addSubview(&surface);
                    badges.push(BadgePillView {
                        surface,
                        label: lbl,
                        natural_width,
                    });
                }
                Self::BadgeRow { container, badges }
            }
            Node::List { items } => {
                let container = Canvas::new(NSRect::ZERO, mtm);
                let mut rows = Vec::with_capacity(items.len());
                for item in items {
                    let bullet = label("•", 13.0, true, mtm);
                    bullet.setTextColor(Some(&link_color()));
                    container.addSubview(&bullet);

                    let text = wrapping_text(item, 13.0, mtm);
                    text.setTextColor(Some(&NSColor::labelColor()));
                    container.addSubview(&text);

                    rows.push((bullet, text));
                }
                Self::List { container, rows }
            }
        }
    }

    fn relayout(&mut self, width: f64) -> f64 {
        let width = width.max(120.0);
        match self {
            Self::Stack {
                container,
                children,
                gap,
            } => {
                let mut y = 0.0;
                for (idx, child) in children.iter_mut().enumerate() {
                    if idx > 0 {
                        y += *gap;
                    }
                    let h = child.relayout(width);
                    child.root_view().setFrame(rect(0.0, y, width, h));
                    y += h;
                }
                container.setFrameSize(NSSize::new(width, y));
                y
            }
            Self::Card {
                surface,
                title,
                subtitle,
                copy,
                children,
            } => {
                let inner_w = (width - 2.0 * SPACE_MD).max(80.0);
                let copy_w = copy.desired_width().min(inner_w * 0.4);
                let title_w = (inner_w - copy_w - SPACE_SM).max(60.0);
                let mut y = SPACE_MD;
                let title_h = wrapping_height(title, title_w);
                title.setFrame(rect(SPACE_MD, y, title_w, title_h));
                copy.setFrame(rect(
                    width - SPACE_MD - copy_w,
                    (y - 1.0).max(SPACE_SM),
                    copy_w,
                    COPY_BTN_HEIGHT,
                ));
                y += title_h.max(COPY_BTN_HEIGHT - 1.0);
                if let Some(sub) = subtitle {
                    y += 2.0;
                    let sub_h = wrapping_height(sub, inner_w);
                    sub.setFrame(rect(SPACE_MD, y, inner_w, sub_h));
                    y += sub_h;
                }
                for child in children.iter_mut() {
                    y += SPACE_SM;
                    let h = child.relayout(inner_w);
                    child.root_view().setFrame(rect(SPACE_MD, y, inner_w, h));
                    y += h;
                }
                let total_h = y + SPACE_MD;
                surface.setFrameSize(NSSize::new(width, total_h));
                total_h
            }
            Self::MetricRow {
                container,
                tiles,
                copy,
            } => {
                let cols = metric_columns_for(width, tiles.len());
                let mut y = 0.0;
                let mut idx = 0usize;
                while idx < tiles.len() {
                    if idx > 0 {
                        y += SPACE_SM;
                    }
                    let end = (idx + cols).min(tiles.len());
                    let row_count = end - idx;
                    let tile_w = ((width - (row_count.saturating_sub(1) as f64) * SPACE_SM)
                        / row_count as f64)
                        .floor()
                        .max(80.0);
                    let inner_w = (tile_w - 2.0 * SPACE_MD).max(56.0);
                    let value_size = if tile_w < 145.0 { 15.0 } else { 17.0 };

                    // First pass: measure max height across this row so sibling tiles align cleanly.
                    let mut row_heights = Vec::with_capacity(row_count);
                    for tile in &tiles[idx..end] {
                        tile.value.setFont(Some(&tabular_font(value_size, true)));
                        let lbl_h = wrapping_height(&tile.label, inner_w);
                        let val_h = if value_size < 16.0 { 20.0 } else { 22.0 };
                        let mut h = SPACE_MD + lbl_h + SPACE_XS + val_h;
                        if tile.delta.is_some() {
                            h += SPACE_XS + 16.0;
                        }
                        h += SPACE_MD;
                        row_heights.push((lbl_h, val_h, h));
                    }
                    let row_h = row_heights
                        .iter()
                        .map(|(_, _, h)| *h)
                        .fold(0.0_f64, f64::max);

                    for (offset, tile) in tiles[idx..end].iter().enumerate() {
                        let (lbl_h, val_h, _) = row_heights[offset];
                        let x = offset as f64 * (tile_w + SPACE_SM);
                        // Absorb floor rounding remainder on the last tile in the row for flush right edge.
                        let actual_w = if offset + 1 == row_count {
                            (width - x).max(tile_w)
                        } else {
                            tile_w
                        };
                        let tile_inner_w = (actual_w - 2.0 * SPACE_MD).max(56.0);
                        tile.surface.setFrame(rect(x, y, actual_w, row_h));
                        let mut ty = SPACE_MD;
                        tile.label.setFrame(rect(SPACE_MD, ty, tile_inner_w, lbl_h));
                        ty += lbl_h + SPACE_XS;
                        tile.value.setFrame(rect(SPACE_MD, ty, tile_inner_w, val_h));
                        ty += val_h + SPACE_XS;
                        if let Some(delta) = &tile.delta {
                            delta.setFrame(rect(SPACE_MD, ty, tile_inner_w, 16.0));
                        }
                    }

                    y += row_h;
                    idx = end;
                }
                let copy_w = copy.desired_width().min(width);
                y += SPACE_XS;
                copy.setFrame(rect((width - copy_w).max(0.0), y, copy_w, COPY_BTN_HEIGHT));
                y += COPY_BTN_HEIGHT;
                container.setFrameSize(NSSize::new(width, y));
                y
            }
            Self::Table {
                surface,
                headers,
                rows,
                footer_caption,
                copy,
                col_weights,
                numeric_cols,
            } => {
                let ncols = headers.len();
                let usable_w = (width - 2.0 * SPACE_MD).max(80.0);
                let col_widths = compute_table_col_widths(col_weights, numeric_cols, usable_w);
                let mut col_xs = Vec::with_capacity(ncols);
                let mut cx = SPACE_MD;
                for &cw in &col_widths {
                    col_xs.push(cx);
                    cx += cw + SPACE_SM;
                }

                // Header row (IBM Carbon compact vertical rhythm, optically centered).
                let mut hdr_text_h = 16.0_f64;
                for (col, field) in headers.iter().enumerate() {
                    hdr_text_h = hdr_text_h.max(wrapping_height(field, col_widths[col]));
                }
                for (col, field) in headers.iter().enumerate() {
                    field.setFrame(rect(col_xs[col], SPACE_SM + 1.0, col_widths[col], hdr_text_h));
                }
                let header_h = hdr_text_h + 2.0 * SPACE_SM - 1.0;
                let mut y = header_h;
                let mut separators = Vec::new();
                if !rows.is_empty() {
                    separators.push(y);
                }

                for (r_idx, row) in rows.iter().enumerate() {
                    let mut row_text_h = 16.0_f64;
                    for (col, field) in row.iter().enumerate() {
                        row_text_h = row_text_h.max(wrapping_height(field, col_widths[col]));
                    }
                    for (col, field) in row.iter().enumerate() {
                        field.setFrame(rect(
                            col_xs[col],
                            y + SPACE_SM + 1.0,
                            col_widths[col],
                            row_text_h,
                        ));
                    }
                    y += row_text_h + 2.0 * SPACE_SM - 1.0;
                    if r_idx + 1 < rows.len() {
                        separators.push(y);
                    }
                }

                separators.push(y);
                let copy_w = copy.desired_width().min(usable_w * 0.45);
                let cap_w = (usable_w - copy_w - SPACE_SM).max(40.0);
                footer_caption.setFrame(rect(SPACE_MD, y + 6.0, cap_w, 15.0));
                copy.setFrame(rect(
                    width - SPACE_MD - copy_w,
                    y + (TABLE_FOOTER_HEIGHT - COPY_BTN_HEIGHT) / 2.0,
                    copy_w,
                    COPY_BTN_HEIGHT,
                ));
                y += TABLE_FOOTER_HEIGHT;

                surface.set_metrics(header_h, separators);
                surface.setFrameSize(NSSize::new(width, y));
                y
            }
            Self::BarChart {
                surface,
                title,
                copy,
                rows,
            } => {
                let inner_w = (width - 2.0 * SPACE_MD).max(80.0);
                let copy_w = copy.desired_width().min(inner_w * 0.4);
                let title_w = (inner_w - copy_w - SPACE_SM).max(60.0);
                let mut y = SPACE_MD;
                let title_h = wrapping_height(title, title_w);
                title.setFrame(rect(SPACE_MD, y, title_w, title_h));
                copy.setFrame(rect(
                    width - SPACE_MD - copy_w,
                    (y - 1.0).max(SPACE_SM),
                    copy_w,
                    COPY_BTN_HEIGHT,
                ));
                y += title_h.max(COPY_BTN_HEIGHT - 1.0) + SPACE_SM;

                for (idx, row) in rows.iter().enumerate() {
                    if idx > 0 {
                        y += SPACE_SM;
                    }
                    let val_w = (row.value.intrinsicContentSize().width.ceil() + 6.0)
                        .clamp(36.0, (inner_w * 0.48).max(36.0));
                    let lbl_w = (inner_w - val_w - SPACE_SM).max(40.0);
                    row.label.setFrame(rect(SPACE_MD, y, lbl_w, 17.0));
                    row.value
                        .setFrame(rect(SPACE_MD + inner_w - val_w, y, val_w, 17.0));
                    y += 17.0 + SPACE_XS;
                    row.track
                        .setFrame(rect(SPACE_MD, y, inner_w, BAR_TRACK_HEIGHT));
                    y += BAR_TRACK_HEIGHT;
                }
                let total_h = y + SPACE_MD;
                surface.setFrameSize(NSSize::new(width, total_h));
                total_h
            }
            Self::Callout {
                surface,
                title,
                body,
            } => {
                let left_pad = SPACE_LG;
                let right_pad = SPACE_MD;
                let inner_w = (width - left_pad - right_pad).max(80.0);
                let mut y = SPACE_MD;
                let title_h = wrapping_height(title, inner_w);
                title.setFrame(rect(left_pad, y, inner_w, title_h));
                y += title_h + SPACE_XS;
                let body_h = wrapping_height(body, inner_w);
                body.setFrame(rect(left_pad, y, inner_w, body_h));
                y += body_h + SPACE_MD;
                surface.setFrameSize(NSSize::new(width, y));
                y
            }
            Self::BadgeRow { container, badges } => {
                let mut x = 0.0;
                let mut y = 0.0;
                for badge in badges.iter() {
                    let pill_w = badge.natural_width.min(width);
                    if x > 0.0 && x + pill_w > width + 0.5 {
                        x = 0.0;
                        y += BADGE_HEIGHT + SPACE_SM;
                    }
                    badge.surface.setFrame(rect(x, y, pill_w, BADGE_HEIGHT));
                    let lbl_h = badge.label.intrinsicContentSize().height.ceil().clamp(13.0, 16.0);
                    let lbl_y = ((BADGE_HEIGHT - lbl_h) / 2.0).round();
                    badge.label.setFrame(rect(
                        SPACE_SM,
                        lbl_y,
                        (pill_w - 2.0 * SPACE_SM).max(16.0),
                        lbl_h,
                    ));
                    x += pill_w + SPACE_SM;
                }
                let total_h = if badges.is_empty() {
                    0.0
                } else {
                    y + BADGE_HEIGHT
                };
                container.setFrameSize(NSSize::new(width, total_h));
                total_h
            }
            Self::List { container, rows } => {
                let indent = SPACE_LG;
                let text_w = (width - indent).max(60.0);
                let mut y = 0.0;
                for (idx, (bullet, text)) in rows.iter().enumerate() {
                    if idx > 0 {
                        y += SPACE_SM;
                    }
                    let h = wrapping_height(text, text_w);
                    bullet.setFrame(rect(SPACE_XS, y, 12.0, 18.0));
                    text.setFrame(rect(indent, y, text_w, h));
                    y += h;
                }
                container.setFrameSize(NSSize::new(width, y));
                y
            }
        }
    }
}

pub(crate) fn metric_columns_for(width: f64, count: usize) -> usize {
    if count <= 1 {
        return 1;
    }
    if width >= 400.0 {
        if count <= 3 {
            count
        } else if width >= 540.0 {
            count.min(4)
        } else {
            2
        }
    } else if width >= 260.0 {
        2
    } else {
        1
    }
}

fn compute_table_col_widths(weights: &[f64], numeric_cols: &[bool], usable_w: f64) -> Vec<f64> {
    let ncols = weights.len();
    if ncols == 0 {
        return Vec::new();
    }
    let total_gap = (ncols.saturating_sub(1) as f64) * SPACE_SM;
    let available = (usable_w - total_gap).max(ncols as f64 * 32.0);
    let min_col = (available / ncols as f64).min(56.0);

    // Clamp raw weight ratios so one wide column never crushes sibling columns.
    let adjusted: Vec<f64> = weights
        .iter()
        .enumerate()
        .map(|(idx, &w)| {
            let cap = if numeric_cols.get(idx).copied().unwrap_or(false) {
                120.0
            } else {
                260.0
            };
            w.clamp(min_col, cap)
        })
        .collect();
    let sum: f64 = adjusted.iter().sum::<f64>().max(1.0);
    let mut widths: Vec<f64> = adjusted
        .iter()
        .map(|&w| ((w / sum) * available).floor().max(min_col))
        .collect();

    // Normalize sum strictly to `available` so columns stay flush inside bounds.
    let current_sum: f64 = widths.iter().sum();
    let diff = available - current_sum;
    if diff > 0.0 {
        if let Some(widest) = widths
            .iter()
            .enumerate()
            .max_by(|(_, a), (_, b)| a.total_cmp(b))
            .map(|(i, _)| i)
        {
            widths[widest] += diff;
        }
    } else if diff < 0.0 {
        let mut excess = -diff;
        for w in &mut widths {
            let shrink = (*w - min_col).max(0.0).min(excess);
            *w -= shrink;
            excess -= shrink;
            if excess <= 0.0 {
                break;
            }
        }
        // Final proportional clamp if even min_col exceeded tiny widths.
        if excess > 0.5 {
            let scale = available / widths.iter().sum::<f64>().max(1.0);
            for w in &mut widths {
                *w = (*w * scale).floor().max(16.0);
            }
        }
    }
    widths
}

// ---------------------------------------------------------------------------
// Mixed Markdown + OpenUI Bubble Body Container
// ---------------------------------------------------------------------------

enum RichSegmentView {
    Markdown(Retained<NSTextView>),
    Widget(NodeView),
}

pub(crate) struct RichBody {
    pub(crate) view: Retained<Canvas>,
    segments: Vec<MessageSegment>,
    views: Vec<RichSegmentView>,
    pub(crate) height: f64,
}

impl RichBody {
    pub(crate) fn new(segments: Vec<MessageSegment>, mtm: MainThreadMarker) -> Self {
        let view = Canvas::new(NSRect::ZERO, mtm);
        let views = Self::build_views(&view, &segments, mtm);
        Self {
            view,
            segments,
            views,
            height: 0.0,
        }
    }

    fn build_views(
        parent: &Canvas,
        segments: &[MessageSegment],
        mtm: MainThreadMarker,
    ) -> Vec<RichSegmentView> {
        let mut out = Vec::with_capacity(segments.len());
        for segment in segments {
            match segment {
                MessageSegment::Markdown(md) => {
                    let tv = bubble_text_view(mtm);
                    set_bubble_text(&tv, md, true, 14.0);
                    parent.addSubview(&tv);
                    out.push(RichSegmentView::Markdown(tv));
                }
                MessageSegment::OpenUI(doc) => {
                    let node = NodeView::build(&doc.root, true, mtm);
                    parent.addSubview(node.root_view());
                    out.push(RichSegmentView::Widget(node));
                }
            }
        }
        out
    }

    /// Update segments incrementally with zero rebuild churn when parsed AST is unchanged
    /// (preventing flicker during live token streaming).
    pub(crate) fn update(&mut self, next: Vec<MessageSegment>, mtm: MainThreadMarker) -> bool {
        if self.segments == next {
            return false;
        }
        // Fast path: only the trailing Markdown prose grew while preceding OpenUI widgets stayed identical.
        if self.segments.len() == next.len()
            && !next.is_empty()
            && self.segments[..next.len() - 1] == next[..next.len() - 1]
            && let (
                Some(MessageSegment::Markdown(new_md)),
                Some(RichSegmentView::Markdown(tv)),
            ) = (next.last(), self.views.last())
        {
            set_bubble_text(tv, new_md, true, 14.0);
            self.segments = next;
            return true;
        }

        for child in self.view.subviews().iter() {
            child.removeFromSuperview();
        }
        self.views = Self::build_views(&self.view, &next, mtm);
        self.segments = next;
        true
    }

    pub(crate) fn relayout(&mut self, width: f64) -> f64 {
        let width = width.max(80.0);
        let mut y = 0.0;
        for (idx, seg) in self.views.iter_mut().enumerate() {
            if idx > 0 {
                y += SPACE_MD;
            }
            match seg {
                RichSegmentView::Markdown(tv) => {
                    let h = measure_text_view_height(tv, width);
                    tv.setFrame(rect(0.0, y, width, h));
                    y += h;
                }
                RichSegmentView::Widget(node) => {
                    let h = node.relayout(width);
                    node.root_view().setFrame(rect(0.0, y, width, h));
                    y += h;
                }
            }
        }
        self.height = y;
        self.view.setFrameSize(NSSize::new(width, y));
        y
    }

    #[cfg_attr(not(debug_assertions), allow(dead_code))]
    pub(crate) fn widget_count(&self) -> usize {
        self.segments
            .iter()
            .filter(|seg| matches!(seg, MessageSegment::OpenUI(_)))
            .count()
    }

    #[cfg_attr(not(debug_assertions), allow(dead_code))]
    pub(crate) fn combined_markdown_text(&self) -> String {
        self.views
            .iter()
            .filter_map(|seg| match seg {
                RichSegmentView::Markdown(tv) => Some(tv.string().to_string()),
                RichSegmentView::Widget(_) => None,
            })
            .collect::<Vec<_>>()
            .join("\n")
    }

    #[cfg_attr(not(debug_assertions), allow(dead_code))]
    pub(crate) fn check_bounds(&self) -> crate::session::Result<()> {
        self.view.layoutSubtreeIfNeeded();
        let root_bounds = self.view.bounds();
        check_subtree_bounds(&self.view, root_bounds.size.width, root_bounds.size.height)
    }
}

#[cfg_attr(not(debug_assertions), allow(dead_code))]
fn check_subtree_bounds(parent: &NSView, max_w: f64, max_h: f64) -> crate::session::Result<()> {
    use objc2::ClassType;
    use objc2_foundation::NSObjectProtocol;

    for child in parent.subviews().iter() {
        if child.isHidden() {
            continue;
        }
        let frame = child.frame();
        if frame.origin.x < -0.5
            || frame.origin.y < -0.5
            || frame.max().x > max_w + 0.5
            || frame.max().y > max_h + 0.5
        {
            return Err(format!(
                "OpenUI subview frame {frame:?} overflowed parent bounds ({max_w:.1} x {max_h:.1})."
            ));
        }
        // Do not inspect AppKit's private internal subviews inside leaf controls.
        let is_leaf = child.isKindOfClass(NSTextField::class())
            || child.isKindOfClass(NSTextView::class())
            || child.isKindOfClass(NSButton::class());
        if !is_leaf && !child.subviews().is_empty() {
            check_subtree_bounds(&child, frame.size.width, frame.size.height)?;
        }
    }
    Ok(())
}

// ---------------------------------------------------------------------------
// Comprehensive unit tests
// ---------------------------------------------------------------------------

#[cfg(test)]
mod tests {
    use super::*;

    fn relative_luminance(c: Rgb) -> f64 {
        let channel = |v: f64| {
            if v <= 0.03928 {
                v / 12.92
            } else {
                ((v + 0.055) / 1.055).powf(2.4)
            }
        };
        0.2126 * channel(c.0) + 0.7152 * channel(c.1) + 0.0722 * channel(c.2)
    }

    fn contrast_ratio(a: Rgb, b: Rgb) -> f64 {
        let l1 = relative_luminance(a);
        let l2 = relative_luminance(b);
        let (hi, lo) = if l1 >= l2 { (l1, l2) } else { (l2, l1) };
        (hi + 0.05) / (lo + 0.05)
    }

    #[test]
    fn parses_all_eight_primitives_with_references_and_comments() {
        let block = r#"
# Solar overview block
// Generated by local worker
root = Stack([card, badges, tips])
card = Card("Solar Fleet Status", [stats, chart, tbl, note], "Live telemetry")
stats = MetricRow([
  Metric("Solar Surplus", "+1.420 W", "+18%", "ok"),
  Metric("Active Fleet", "4 / 5", "150 tok/s", "accent"),
  Metric("Daily Budget", "24.5 Wh", "12% used", "info"),
])
chart = BarChart("Throughput", [
  Bar("gpu-box", 150, 180, "tok/s", "ok"),
  Bar("edge-a", 42.5, 180, "tok/s", "info"),
])
tbl = Table(["Node", "Role", "Draw"], [["gpu-box", "Burst GPU", "180 W"], ["edge-a", "Edge NPU", "15 W"]])
note = Callout("Note", "High surplus allows full GPU burst.", "ok")
badges = BadgeRow([Badge("Solar", "ok"), Badge("Local", "accent"), Badge("Warn", "warn"), Badge("Err", "error")])
tips = List(["Keep workers warm during midday peak", "Queue heavy batch runs overnight"])
"#;
        let doc = parse_openui_block(block, false).expect("valid OpenUI block must parse");
        let Node::Stack { children } = doc.root else {
            panic!("expected root Stack");
        };
        assert_eq!(children.len(), 3);
        let Node::Card {
            title,
            subtitle,
            children: card_children,
        } = &children[0]
        else {
            panic!("expected Card");
        };
        assert_eq!(title, "Solar Fleet Status");
        assert_eq!(subtitle.as_deref(), Some("Live telemetry"));
        assert_eq!(card_children.len(), 4);

        let Node::MetricRow { items } = &card_children[0] else {
            panic!("expected MetricRow");
        };
        assert_eq!(items.len(), 3);
        assert_eq!(items[0].tone, Tone::Ok);
        assert_eq!(items[1].delta.as_deref(), Some("150 tok/s"));

        let Node::BarChart { title, items } = &card_children[1] else {
            panic!("expected BarChart");
        };
        assert_eq!(title, "Throughput");
        assert_eq!(items.len(), 2);
        assert_eq!(items[0].value, 150.0);
        assert_eq!(items[1].value, 42.5);

        let Node::Table { columns, rows } = &card_children[2] else {
            panic!("expected Table");
        };
        assert_eq!(columns, &["Node", "Role", "Draw"]);
        assert_eq!(rows.len(), 2);

        let Node::Callout { title, text, tone } = &card_children[3] else {
            panic!("expected Callout");
        };
        assert_eq!(title, "Note");
        assert_eq!(text, "High surplus allows full GPU burst.");
        assert_eq!(*tone, Tone::Ok);

        let Node::BadgeRow { items } = &children[1] else {
            panic!("expected BadgeRow");
        };
        assert_eq!(items.len(), 4);

        let Node::List { items } = &children[2] else {
            panic!("expected List");
        };
        assert_eq!(items.len(), 2);
    }

    #[test]
    fn supports_kwargs_omitted_root_and_negative_or_float_numbers() {
        let block = r#"
b1 = Bar(label="Grid Delta", value=-3.5, unit="W", tone="warn")
b2 = Bar(label="PV Net", value=12.5, max=20, unit="W", tone="ok")
chart = BarChart(title="Net Flow", items=[b1, b2])
"#;
        let doc = parse_openui_block(block, false).expect("kwargs + omitted root must parse");
        let Node::BarChart { title, items } = doc.root else {
            panic!("expected last binding as root BarChart");
        };
        assert_eq!(title, "Net Flow");
        assert_eq!(items[0].value, -3.5);
        assert_eq!(items[0].max, None);
        assert_eq!(items[0].tone, Tone::Warn);
        assert_eq!(items[1].value, 12.5);
        assert_eq!(items[1].max, Some(20.0));
    }

    #[test]
    fn supports_bare_component_expression_without_binding() {
        let block = r#"Callout(title="Ready", text="All workers online.", tone="info")"#;
        let doc = parse_openui_block(block, false).expect("bare component must parse");
        assert_eq!(
            doc.root,
            Node::Callout {
                title: "Ready".into(),
                text: "All workers online.".into(),
                tone: Tone::Info,
            }
        );
    }

    #[test]
    fn progressive_streaming_renders_completed_bindings_without_crashing() {
        let partial = r#"
root = Stack([stats, chart, note])
stats = MetricRow([
  Metric("Solar Surplus", "+1.420 W", "+18%", "ok"),
  Metric("Active Fleet", "4 / 5", "150 tok/s", "accent")
])
chart = BarChart("Throughput", [
  Bar("gpu-box", 150
"#;
        // Strict mode fails closed on unclosed/partial block.
        assert!(parse_openui_block(partial, false).is_none());

        // Streaming mode parses completed `root` + `stats` and skips not-yet-complete `chart`/`note`.
        let doc = parse_openui_block(partial, true).expect("streaming partial block must parse");
        let Node::Stack { children } = doc.root else {
            panic!("expected Stack");
        };
        assert_eq!(children.len(), 1);
        assert!(matches!(children[0], Node::MetricRow { .. }));

        // Streaming with only `root = Stack([stats])` and nothing defined yet returns None (never blank).
        let header_only = "root = Stack([stats, chart])\nstats = MetricRow([";
        assert!(parse_openui_block(header_only, true).is_none());
    }

    #[test]
    fn enforces_cycle_depth_node_count_and_size_safety_limits() {
        // Direct and mutual cycles fail closed in both strict and streaming mode.
        let cycle = "root = Stack([a])\na = Stack([b])\nb = Stack([a])";
        assert!(parse_openui_block(cycle, false).is_none());
        assert!(parse_openui_block(cycle, true).is_none());

        // Max recursion depth > 6 fails closed.
        let deep = r#"
root = Card("1", [Card("2", [Card("3", [Card("4", [Card("5", [Card("6", [Badge("7")])])])])])])
"#;
        assert!(parse_openui_block(deep, false).is_none());

        // Depth == 6 succeeds.
        let ok_depth = r#"
root = Card("1", [Card("2", [Card("3", [Card("4", [Card("5", [Badge("6")])])])])])
"#;
        assert!(parse_openui_block(ok_depth, false).is_some());

        // > 64 AST nodes fails closed (including DAG expansion blowup).
        let dag_blowup = r#"
root = Stack([a, a])
a = Stack([b, b])
b = Stack([c, c])
c = Stack([d, d])
d = MetricRow([m, m, m, m, m])
m = Metric("X", "1")
"#;
        assert!(parse_openui_block(dag_blowup, false).is_none());

        // > 16 KB block fails closed.
        let huge = format!("root = Callout(\"Big\", \"{}\")", "x".repeat(MAX_BLOCK_BYTES + 10));
        assert!(parse_openui_block(&huge, false).is_none());
    }

    #[test]
    fn malformed_empty_and_unknown_components_fail_closed_to_markdown() {
        assert!(parse_openui_block("", false).is_none());
        assert!(parse_openui_block("# only comments\n// nothing", false).is_none());
        assert!(parse_openui_block("root = UnknownWidget(\"hi\")", false).is_none());
        assert!(parse_openui_block("root = Stack([UnknownWidget(\"x\")])", false).is_none());
        assert!(parse_openui_block("not valid syntax !!!", false).is_none());

        let msg = "Summary before.\n\n```openui\nroot = UnknownChart(\"bad\")\n```\n\nClosing line.";
        let segments = parse_message_segments(msg, false);
        assert_eq!(segments.len(), 1);
        assert!(matches!(&segments[0], MessageSegment::Markdown(text) if text == msg));
    }

    #[test]
    fn splits_mixed_markdown_and_openui_while_ignoring_nested_code_fences() {
        let msg = "Here is the live status:\n\n```openui\nroot = Badge(\"Solar Ready\", \"ok\")\n```\n\nAnd an example fence:\n\n~~~~markdown\n```openui\nroot = Badge(\"Not rendered\", \"warn\")\n```\n~~~~\n\nDone.";
        let segments = parse_message_segments(msg, false);
        assert_eq!(segments.len(), 3);
        assert!(matches!(&segments[0], MessageSegment::Markdown(s) if s.contains("live status")));
        assert!(matches!(&segments[1], MessageSegment::OpenUI(_)));
        assert!(
            matches!(&segments[2], MessageSegment::Markdown(s) if s.contains("Not rendered") && s.contains("Done."))
        );
    }

    #[test]
    fn detects_numeric_table_cells_and_formats_bar_values_cleanly() {
        assert!(is_numeric_cell("180 W"));
        assert!(is_numeric_cell("+1.420 W"));
        assert!(is_numeric_cell("-3.5%"));
        assert!(is_numeric_cell("4 / 5"));
        assert!(is_numeric_cell("0.024 Wh/req"));
        assert!(!is_numeric_cell("Burst GPU"));
        assert!(!is_numeric_cell("edge-a"));
        assert!(!is_numeric_cell(""));

        assert_eq!(format_bar_value(150.0, Some("tok/s")), "150 tok/s");
        assert_eq!(format_bar_value(82.0, Some("%")), "82%");
        assert_eq!(format_bar_value(12.5, Some("W")), "12.5 W");
        assert_eq!(format_bar_value(-3.0, None), "-3");
    }

    #[test]
    fn metric_columns_adapt_responsively_between_narrow_standard_and_wide() {
        // Narrow 456 pt window (~336 pt body): wraps 3 KPIs to 2-up, never 3 crammed tiles.
        assert_eq!(metric_columns_for(336.0, 3), 2);
        assert_eq!(metric_columns_for(336.0, 2), 2);
        assert_eq!(metric_columns_for(220.0, 3), 1);

        // Standard 580 pt window (~450 pt body >= 400 pt): 3 equal horizontal tiles.
        assert_eq!(metric_columns_for(450.0, 3), 3);
        assert_eq!(metric_columns_for(450.0, 4), 2);

        // Wide 1440 pt window (~700 pt body): 4 equal horizontal tiles.
        assert_eq!(metric_columns_for(700.0, 4), 4);
    }

    #[test]
    fn all_tone_foregrounds_meet_wcag_aa_contrast_on_tinted_surfaces() {
        let tones = [
            Tone::Default,
            Tone::Accent,
            Tone::Ok,
            Tone::Warn,
            Tone::Error,
            Tone::Info,
        ];
        for tone in tones {
            let (fg_light, fg_dark) = tone_foreground_rgb(tone);
            let bg_light = mix_rgb(PAPER, tone_accent_rgb(tone, false), 0.12);
            let bg_dark = mix_rgb(INK_2, tone_accent_rgb(tone, true), 0.22);
            let cr_light = contrast_ratio(fg_light, bg_light);
            let cr_dark = contrast_ratio(fg_dark, bg_dark);
            assert!(
                cr_light >= 4.5,
                "Light contrast for {tone:?} too low: {cr_light:.2}:1"
            );
            assert!(
                cr_dark >= 4.5,
                "Dark contrast for {tone:?} too low: {cr_dark:.2}:1"
            );
        }
    }

    #[test]
    fn normalizes_table_row_lengths_standalone_widgets_and_rejects_deep_brackets() {
        let block = r#"
root = Stack([m, b, tbl])
m = Metric("Battery", 86, "+4%", "ok")
b = Badge("Offline Ready", "info")
tbl = Table(["A", "B", "C"], [["only-one"], ["x", "y", "z", "extra"]])
"#;
        let doc = parse_openui_block(block, false).expect("valid block must parse");
        let Node::Stack { children } = doc.root else {
            panic!("expected Stack");
        };
        assert_eq!(children.len(), 3);
        let Node::MetricRow { items } = &children[0] else {
            panic!("standalone Metric should wrap into MetricRow");
        };
        assert_eq!(items[0].value, "86");
        let Node::BadgeRow { items } = &children[1] else {
            panic!("standalone Badge should wrap into BadgeRow");
        };
        assert_eq!(items[0].text, "Offline Ready");
        let Node::Table { columns, rows } = &children[2] else {
            panic!("expected Table");
        };
        assert_eq!(columns.len(), 3);
        assert_eq!(rows[0], vec!["only-one", "", ""]);
        assert_eq!(rows[1], vec!["x", "y", "z"]);

        // Deeply nested brackets fail closed without panicking.
        let deep_brackets = format!("root = {}", "[".repeat(40));
        assert!(parse_openui_block(&deep_brackets, false).is_none());
        assert!(parse_openui_block(&deep_brackets, true).is_none());
    }

    #[test]
    fn streaming_partial_tokens_keep_ast_stable_to_avoid_flicker() {
        let frame1 = "Summary:\n\n```openui\nroot = Stack([stats, chart])\nstats = MetricRow([Metric(\"PV\", \"1.8 kW\", \"+9%\", \"ok\")])\nchart = Bar";
        let frame2 = "Summary:\n\n```openui\nroot = Stack([stats, chart])\nstats = MetricRow([Metric(\"PV\", \"1.8 kW\", \"+9%\", \"ok\")])\nchart = BarChart(\"Load\", [Bar(\"gpu\", 12";
        let segs1 = parse_message_segments(frame1, true);
        let segs2 = parse_message_segments(frame2, true);
        assert_eq!(segs1.len(), 2);
        assert_eq!(segs1, segs2);
    }

    #[test]
    fn formats_table_tsv_and_openui_containers_cleanly_for_copy() {
        let cols = vec!["Worker".into(), "Draw".into(), "Latency".into()];
        let rows = vec![
            vec!["gpu-box".into(), "180 W".into(), "165 ms".into()],
            vec!["edge-a\tfast".into(), "15 W\npeak".into(), "210 ms".into()],
        ];
        let tsv = format_table_tsv(&cols, &rows);
        assert_eq!(
            tsv,
            "Worker\tDraw\tLatency\ngpu-box\t180 W\t165 ms\nedge-a fast\t15 W peak\t210 ms"
        );

        let metrics = vec![
            MetricItem {
                label: "Solar Surplus".into(),
                value: "+1.610 W".into(),
                delta: Some("+18%".into()),
                tone: Tone::Ok,
            },
            MetricItem {
                label: "Daily Budget".into(),
                value: "24.5 Wh".into(),
                delta: None,
                tone: Tone::Info,
            },
        ];
        assert_eq!(
            format_metrics_markdown(&metrics),
            "- **Solar Surplus:** +1.610 W (+18%)\n- **Daily Budget:** 24.5 Wh"
        );

        let bars = vec![
            BarItem {
                label: "gpu-box".into(),
                value: 150.0,
                max: Some(180.0),
                unit: Some("tok/s".into()),
                tone: Tone::Ok,
            },
            BarItem {
                label: "edge-a".into(),
                value: 42.5,
                max: Some(180.0),
                unit: Some("tok/s".into()),
                tone: Tone::Info,
            },
        ];
        assert_eq!(
            format_barchart_markdown("Decode Throughput", &bars),
            "### Decode Throughput\ngpu-box\t150 tok/s\nedge-a\t42.5 tok/s"
        );

        let card = Node::Card {
            title: "Worker Telemetry".into(),
            subtitle: Some("Live local fleet".into()),
            children: vec![
                Node::Table {
                    columns: cols,
                    rows: vec![vec!["gpu-box".into(), "180 W".into(), "165 ms".into()]],
                },
                Node::Callout {
                    title: "Ready".into(),
                    text: "High surplus.".into(),
                    tone: Tone::Ok,
                },
            ],
        };
        let exported = format_node_copy_text(&card);
        assert!(exported.contains("### Worker Telemetry"));
        assert!(exported.contains("*Live local fleet*"));
        assert!(exported.contains("Worker\tDraw\tLatency\ngpu-box\t180 W\t165 ms"));
        assert!(exported.contains("> **Ready:** High surplus."));
    }
}
