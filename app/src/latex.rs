//! Convert common LaTeX math fragments to readable Unicode text.
//!
//! This is deliberately a presentation converter, not a TeX engine: it handles
//! the mathematical notation that appears in household answers and dossiers
//! (symbols, fractions, roots, scripts, accents and common operators) without
//! adding a JavaScript runtime or a network dependency to the native app.

struct MathParser {
    chars: Vec<char>,
    pos: usize,
}

pub fn render(source: &str) -> String {
    let mut parser = MathParser {
        chars: source.chars().collect(),
        pos: 0,
    };
    let mut output = parser.sequence(None);
    while output.contains("  ") {
        output = output.replace("  ", " ");
    }
    output.trim().to_owned()
}

impl MathParser {
    fn peek(&self) -> Option<char> {
        self.chars.get(self.pos).copied()
    }

    fn next(&mut self) -> Option<char> {
        let character = self.peek()?;
        self.pos += 1;
        Some(character)
    }

    fn skip_spaces(&mut self) {
        while self.peek().is_some_and(char::is_whitespace) {
            self.pos += 1;
        }
    }

    fn sequence(&mut self, stop: Option<char>) -> String {
        let mut output = String::new();
        while let Some(character) = self.peek() {
            if Some(character) == stop {
                self.next();
                break;
            }
            match character {
                '{' => {
                    self.next();
                    output.push_str(&self.sequence(Some('}')));
                }
                '}' => {
                    self.next();
                }
                '\\' => {
                    self.next();
                    output.push_str(&self.command());
                }
                '^' => {
                    self.next();
                    let atom = self.argument();
                    output.push_str(&script(&atom, true));
                }
                '_' => {
                    self.next();
                    let atom = self.argument();
                    output.push_str(&script(&atom, false));
                }
                '$' => {
                    self.next();
                }
                '&' | '~' => {
                    self.next();
                    output.push(' ');
                }
                '-' => {
                    self.next();
                    output.push('−');
                }
                '\n' => {
                    self.next();
                }
                c if c.is_whitespace() => {
                    self.next();
                    if !output.ends_with(' ') {
                        output.push(' ');
                    }
                }
                c => {
                    self.next();
                    output.push(c);
                }
            }
        }
        output
    }

    fn argument(&mut self) -> String {
        self.skip_spaces();
        match self.peek() {
            Some('{') => {
                self.next();
                self.sequence(Some('}'))
            }
            Some('\\') => {
                self.next();
                self.command()
            }
            Some(_) => self.next().map(|c| c.to_string()).unwrap_or_default(),
            None => String::new(),
        }
    }

    fn raw_group(&mut self) -> String {
        self.skip_spaces();
        match self.peek() {
            Some('{') => {}
            Some('\\') => {
                self.next();
                return self.command();
            }
            Some(_) => return self.next().map(|c| c.to_string()).unwrap_or_default(),
            None => return String::new(),
        }
        self.next();
        let mut depth = 1usize;
        let mut raw = String::new();
        while let Some(character) = self.next() {
            match character {
                '{' => {
                    depth += 1;
                    raw.push(character);
                }
                '}' => {
                    depth -= 1;
                    if depth == 0 {
                        break;
                    }
                    raw.push(character);
                }
                '\\' => {
                    if let Some(next) = self.peek() {
                        if matches!(next, '%' | '$' | '#' | '&' | '_' | '{' | '}' | ' ') {
                            raw.push(next);
                            self.next();
                        } else {
                            raw.push('\\');
                        }
                    } else {
                        raw.push('\\');
                    }
                }
                _ => raw.push(character),
            }
        }
        raw
    }

    fn delimiter(&mut self) -> String {
        self.skip_spaces();
        match self.peek() {
            Some('\\') => {
                self.next();
                self.command()
            }
            Some('.') => {
                self.next();
                String::new()
            }
            Some(character) => {
                self.next();
                character.to_string()
            }
            None => String::new(),
        }
    }

    fn command(&mut self) -> String {
        let Some(first) = self.next() else {
            return String::new();
        };
        if !first.is_alphabetic() {
            return match first {
                '\\' => ' '.to_string(),
                ',' | ';' | ':' | '!' | ' ' => ' '.to_string(),
                '{' | '}' | '%' | '$' | '_' | '&' | '#' => first.to_string(),
                '|' => '‖'.to_string(),
                other => other.to_string(),
            };
        }
        let mut name = String::from(first);
        while self.peek().is_some_and(char::is_alphabetic) {
            name.push(self.next().unwrap());
        }
        match name.as_str() {
            "frac" | "dfrac" | "tfrac" | "cfrac" => {
                let numerator = self.argument();
                let denominator = self.argument();
                fraction(&numerator, &denominator)
            }
            "sqrt" => {
                self.skip_spaces();
                let index = if self.peek() == Some('[') {
                    self.next();
                    Some(self.sequence(Some(']')))
                } else {
                    None
                };
                let radicand = self.argument();
                root(&radicand, index.as_deref())
            }
            "text" | "textrm" | "textbf" | "textit" | "mbox" | "operatorname" | "mathrm"
            | "mathbf" | "mathit" | "mathsf" | "mathtt" | "mathfrak" => self.raw_group(),
            "mathcal" | "mathscr" => {
                let raw = self.raw_group();
                raw.chars().map(script_letter).collect()
            }
            "mathbb" => {
                let raw = self.raw_group();
                raw.chars().map(double_struck).collect()
            }
            "left" | "right" | "middle" => self.delimiter(),
            "big" | "Big" | "bigg" | "Bigg" | "bigl" | "bigr" | "Bigl" | "Bigr" | "biggl"
            | "biggr" | "Biggl" | "Biggr" => self.delimiter(),
            "limits" | "nolimits" | "displaystyle" | "textstyle" | "scriptstyle"
            | "scriptscriptstyle" => String::new(),
            "begin" | "end" => {
                let _ = self.raw_group();
                String::new()
            }
            "label" | "tag" | "overline" | "underline" | "widehat" | "widetilde" | "vec"
            | "hat" | "bar" | "tilde" | "dot" | "ddot" => {
                if name == "label" || name == "tag" {
                    let _ = self.raw_group();
                    return String::new();
                }
                let argument = self.argument();
                match name.as_str() {
                    "overline" => combining(&argument, '\u{0305}'),
                    "widehat" | "hat" => combining(&argument, '\u{0302}'),
                    "widetilde" | "tilde" => combining(&argument, '\u{0303}'),
                    "vec" => combining(&argument, '\u{20d7}'),
                    "bar" => combining(&argument, '\u{0304}'),
                    "dot" => combining(&argument, '\u{0307}'),
                    "ddot" => combining(&argument, '\u{0308}'),
                    _ => argument,
                }
            }
            "nonumber" | "notag" | "relax" => String::new(),
            "quad" | "qquad" => "  ".to_string(),
            "ldots" | "dots" | "textellipsis" => "…".to_string(),
            "cdots" => "⋯".to_string(),
            "vdots" => "⋮".to_string(),
            "ddots" => "⋱".to_string(),
            "sin" | "cos" | "tan" | "cot" | "sec" | "csc" | "arcsin" | "arccos" | "arctan"
            | "sinh" | "cosh" | "tanh" | "log" | "ln" | "exp" | "lim" | "max" | "min"
            | "sup" | "inf" | "det" | "gcd" | "arg" | "deg" | "dim" | "ker" | "hom" => name,
            _ => match symbol(&name) {
                Some(symbol) => symbol.to_string(),
                None => name,
            },
        }
    }
}

fn fraction(numerator: &str, denominator: &str) -> String {
    let numerator = numerator.trim();
    let denominator = denominator.trim();
    if numerator.is_empty() || denominator.is_empty() {
        return format!("{numerator}/{denominator}");
    }
    let simple = |value: &str| {
        value.chars().all(|character| {
            character.is_alphanumeric()
                || matches!(character, 'π' | 'θ' | 'α' | 'β' | 'γ' | 'λ' | 'μ' | 'ω' | '∞')
        })
    };
    if simple(numerator) && simple(denominator) {
        format!("{numerator}/{denominator}")
    } else if simple(denominator) {
        format!("({numerator})/{denominator}")
    } else if simple(numerator) {
        format!("{numerator}/({denominator})")
    } else {
        format!("({numerator})/({denominator})")
    }
}

fn root(radicand: &str, index: Option<&str>) -> String {
    let radicand = radicand.trim();
    let prefix = match index.map(str::trim).filter(|index| !index.is_empty()) {
        Some("2") | None => "√".to_string(),
        Some(index) => match script(index, true) {
            mapped if !mapped.is_empty() => format!("{mapped}√"),
            _ => format!("{index}√"),
        },
    };
    if radicand.chars().count() <= 1 {
        format!("{prefix}{radicand}")
    } else {
        format!("{prefix}({radicand})")
    }
}

fn combining(argument: &str, mark: char) -> String {
    let mut output = String::new();
    for character in argument.chars() {
        output.push(character);
        if !character.is_whitespace() {
            output.push(mark);
        }
    }
    output
}

fn script(atom: &str, superscript: bool) -> String {
    let atom = atom.trim();
    if atom.is_empty() {
        return String::new();
    }
    let table: fn(char) -> Option<char> = if superscript {
        superscript_char
    } else {
        subscript_char
    };
    let mut mapped = String::new();
    let mut complete = true;
    for character in atom.chars() {
        if character.is_whitespace() {
            continue;
        }
        match table(character) {
            Some(value) => mapped.push(value),
            None => {
                complete = false;
                break;
            }
        }
    }
    if complete && !mapped.is_empty() {
        return mapped;
    }
    let marker = if superscript { '^' } else { '_' };
    if atom.chars().count() == 1 {
        format!("{marker}{atom}")
    } else {
        format!("{marker}({atom})")
    }
}

fn subscript_char(character: char) -> Option<char> {
    Some(match character {
        '0' => '₀',
        '1' => '₁',
        '2' => '₂',
        '3' => '₃',
        '4' => '₄',
        '5' => '₅',
        '6' => '₆',
        '7' => '₇',
        '8' => '₈',
        '9' => '₉',
        '+' => '₊',
        '-' | '−' => '₋',
        '=' => '₌',
        '(' => '₍',
        ')' => '₎',
        'a' => 'ₐ',
        'e' => 'ₑ',
        'h' => 'ₕ',
        'i' => 'ᵢ',
        'j' => 'ⱼ',
        'k' => 'ₖ',
        'l' => 'ₗ',
        'm' => 'ₘ',
        'n' => 'ₙ',
        'o' => 'ₒ',
        'p' => 'ₚ',
        'r' => 'ᵣ',
        's' => 'ₛ',
        't' => 'ₜ',
        'u' => 'ᵤ',
        'v' => 'ᵥ',
        'x' => 'ₓ',
        'β' => 'ᵦ',
        'γ' => 'ᵧ',
        'ρ' => 'ᵨ',
        'φ' => 'ᵩ',
        'χ' => 'ᵪ',
        _ => return None,
    })
}

fn superscript_char(character: char) -> Option<char> {
    Some(match character {
        '0' => '⁰',
        '1' => '¹',
        '2' => '²',
        '3' => '³',
        '4' => '⁴',
        '5' => '⁵',
        '6' => '⁶',
        '7' => '⁷',
        '8' => '⁸',
        '9' => '⁹',
        '+' => '⁺',
        '-' | '−' => '⁻',
        '=' => '⁼',
        '(' => '⁽',
        ')' => '⁾',
        'a' => 'ᵃ',
        'b' => 'ᵇ',
        'c' => 'ᶜ',
        'd' => 'ᵈ',
        'e' => 'ᵉ',
        'f' => 'ᶠ',
        'g' => 'ᵍ',
        'h' => 'ʰ',
        'i' => 'ⁱ',
        'j' => 'ʲ',
        'k' => 'ᵏ',
        'l' => 'ˡ',
        'm' => 'ᵐ',
        'n' => 'ⁿ',
        'o' => 'ᵒ',
        'p' => 'ᵖ',
        'r' => 'ʳ',
        's' => 'ˢ',
        't' => 'ᵗ',
        'u' => 'ᵘ',
        'v' => 'ᵛ',
        'w' => 'ʷ',
        'x' => 'ˣ',
        'y' => 'ʸ',
        'z' => 'ᶻ',
        'A' => 'ᴬ',
        'B' => 'ᴮ',
        'D' => 'ᴰ',
        'E' => 'ᴱ',
        'G' => 'ᴳ',
        'H' => 'ᴴ',
        'I' => 'ᴵ',
        'J' => 'ᴶ',
        'K' => 'ᴷ',
        'L' => 'ᴸ',
        'M' => 'ᴹ',
        'N' => 'ᴺ',
        'O' => 'ᴼ',
        'P' => 'ᴾ',
        'R' => 'ᴿ',
        'T' => 'ᵀ',
        'U' => 'ᵁ',
        'V' => 'ⱽ',
        'W' => 'ᵂ',
        'α' => 'ᵅ',
        'β' => 'ᵝ',
        'γ' => 'ᵞ',
        'δ' => 'ᵟ',
        'ε' => 'ᵋ',
        'θ' => 'ᶿ',
        'ι' => 'ᶥ',
        'φ' => 'ᵠ',
        'χ' => 'ᵡ',
        _ => return None,
    })
}

fn script_letter(character: char) -> char {
    match character {
        'A' => '𝒜',
        'B' => 'ℬ',
        'C' => '𝒞',
        'D' => '𝒟',
        'E' => 'ℰ',
        'F' => 'ℱ',
        'G' => '𝒢',
        'H' => 'ℋ',
        'I' => 'ℐ',
        'J' => '𝒥',
        'K' => '𝒦',
        'L' => 'ℒ',
        'M' => 'ℳ',
        'N' => '𝒩',
        'O' => '𝒪',
        'P' => '𝒫',
        'Q' => '𝒬',
        'R' => 'ℛ',
        'S' => '𝒮',
        'T' => '𝒯',
        'U' => '𝒰',
        'V' => '𝒱',
        'W' => '𝒲',
        'X' => '𝒳',
        'Y' => '𝒴',
        'Z' => '𝒵',
        other => other,
    }
}

fn double_struck(character: char) -> char {
    match character {
        'A' => '𝔸',
        'B' => '𝔹',
        'C' => 'ℂ',
        'D' => '𝔻',
        'E' => '𝔼',
        'F' => '𝔽',
        'G' => '𝔾',
        'H' => 'ℍ',
        'I' => '𝕀',
        'J' => '𝕁',
        'K' => '𝕂',
        'L' => '𝕃',
        'M' => '𝕄',
        'N' => 'ℕ',
        'O' => '𝕆',
        'P' => 'ℙ',
        'Q' => 'ℚ',
        'R' => 'ℝ',
        'S' => '𝕊',
        'T' => '𝕋',
        'U' => '𝕌',
        'V' => '𝕍',
        'W' => '𝕎',
        'X' => '𝕏',
        'Y' => '𝕐',
        'Z' => 'ℤ',
        '0' => '𝟘',
        '1' => '𝟙',
        '2' => '𝟚',
        '3' => '𝟛',
        '4' => '𝟜',
        '5' => '𝟝',
        '6' => '𝟞',
        '7' => '𝟟',
        '8' => '𝟠',
        '9' => '𝟡',
        other => other,
    }
}

fn symbol(name: &str) -> Option<&'static str> {
    Some(match name {
        "alpha" => "α",
        "beta" => "β",
        "gamma" => "γ",
        "delta" => "δ",
        "epsilon" | "varepsilon" => "ε",
        "zeta" => "ζ",
        "eta" => "η",
        "theta" | "vartheta" => "θ",
        "iota" => "ι",
        "kappa" => "κ",
        "lambda" => "λ",
        "mu" => "μ",
        "nu" => "ν",
        "xi" => "ξ",
        "pi" | "varpi" => "π",
        "rho" | "varrho" => "ρ",
        "sigma" | "varsigma" => "σ",
        "tau" => "τ",
        "upsilon" => "υ",
        "phi" | "varphi" => "φ",
        "chi" => "χ",
        "psi" => "ψ",
        "omega" => "ω",
        "Gamma" => "Γ",
        "Delta" => "Δ",
        "Theta" => "Θ",
        "Lambda" => "Λ",
        "Xi" => "Ξ",
        "Pi" => "Π",
        "Sigma" => "Σ",
        "Phi" => "Φ",
        "Psi" => "Ψ",
        "Omega" => "Ω",
        "times" => "×",
        "div" => "÷",
        "cdot" | "cdots" => "·",
        "pm" => "±",
        "mp" => "∓",
        "ast" => "∗",
        "star" => "⋆",
        "circ" => "°",
        "bullet" => "•",
        "leq" | "le" => "≤",
        "geq" | "ge" => "≥",
        "neq" | "ne" => "≠",
        "approx" => "≈",
        "equiv" => "≡",
        "sim" => "∼",
        "simeq" => "≃",
        "cong" => "≅",
        "propto" => "∝",
        "lt" => "<",
        "gt" => ">",
        "infty" => "∞",
        "partial" => "∂",
        "nabla" => "∇",
        "sum" => "∑",
        "prod" => "∏",
        "int" => "∫",
        "iint" => "∬",
        "iiint" => "∭",
        "oint" => "∮",
        "to" | "rightarrow" | "longrightarrow" => "→",
        "leftarrow" | "longleftarrow" => "←",
        "leftrightarrow" | "longleftrightarrow" => "↔",
        "Rightarrow" | "implies" => "⇒",
        "Leftarrow" => "⇐",
        "Leftrightarrow" | "iff" => "⇔",
        "mapsto" => "↦",
        "uparrow" => "↑",
        "downarrow" => "↓",
        "in" => "∈",
        "notin" => "∉",
        "ni" => "∋",
        "subset" => "⊂",
        "subseteq" => "⊆",
        "supset" => "⊃",
        "supseteq" => "⊇",
        "cup" => "∪",
        "cap" => "∩",
        "emptyset" | "varnothing" => "∅",
        "forall" => "∀",
        "exists" => "∃",
        "nexists" => "∄",
        "neg" | "lnot" => "¬",
        "land" | "wedge" => "∧",
        "lor" | "vee" => "∨",
        "oplus" => "⊕",
        "otimes" => "⊗",
        "perp" => "⊥",
        "parallel" => "∥",
        "angle" => "∠",
        "triangle" => "△",
        "square" => "□",
        "Box" => "□",
        "degree" => "°",
        "prime" => "′",
        "hbar" => "ℏ",
        "ell" => "ℓ",
        "Re" => "ℜ",
        "Im" => "ℑ",
        "aleph" => "ℵ",
        "AA" => "Å",
        "aa" => "å",
        "O" => "Ø",
        "o" => "ø",
        "l" => "ł",
        "L" => "Ł",
        "ss" => "ß",
        "ae" => "æ",
        "AE" => "Æ",
        "oe" => "œ",
        "OE" => "Œ",
        "dag" => "†",
        "ddag" => "‡",
        "S" => "§",
        "P" => "¶",
        "copyright" => "©",
        "pounds" => "£",
        "euro" => "€",
        "cent" => "¢",
        "yen" => "¥",
        "checkmark" => "✓",
        _ => return None,
    })
}
