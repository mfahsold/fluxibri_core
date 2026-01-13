#!/usr/bin/env python3
"""
Configuration Usage Analyzer
Analyzes how configuration is currently used in the codebase and identifies gaps.
"""

import os
import re
import json
import argparse
from pathlib import Path
from collections import defaultdict
from typing import Dict, List, Tuple, Set

class ConfigAnalyzer:
    """Analyzes configuration patterns in the codebase."""

    def __init__(self, repo_root: str):
        self.repo_root = Path(repo_root)
        self.results = {
            'env_vars': set(),  # Variables defined in .env
            'viper_defaults': {},  # Variables with defaults in code
            'env_lookups': defaultdict(list),  # os.Getenv() calls
            'viper_lookups': defaultdict(list),  # viper.Get*() calls
            'hardcoded_urls': [],
            'hardcoded_timeouts': [],
            'missing_defaults': set(),  # Used but no default
        }

    def analyze_env_file(self):
        """Parse .env file to find defined variables."""
        env_file = self.repo_root / '.env'
        if not env_file.exists():
            print(f"⚠️  .env file not found at {env_file}")
            return

        with open(env_file) as f:
            for line in f:
                line = line.strip()
                if line and not line.startswith('#') and '=' in line:
                    key = line.split('=')[0].strip()
                    self.results['env_vars'].add(key)

        print(f"✓ Found {len(self.results['env_vars'])} variables in .env")

    def analyze_go_files(self):
        """Analyze Go source files for config usage."""
        print("🔍 Scanning Go files...")

        patterns = {
            'viper_default': re.compile(r'viper\.SetDefault\(["\'](\w+)["\'],\s*(.+?)\)'),
            'viper_get': re.compile(r'viper\.Get(?:String|Int|Bool|Float64|Duration|StringSlice)?\(["\'](\w+)["\']'),
            'os_getenv': re.compile(r'os\.Getenv\(["\'](\w+)["\']'),
            'url_pattern': re.compile(r'(https?://|localhost:|127\.0\.0\.1:|0\.0\.0\.0:)\S+'),
            'timeout_pattern': re.compile(r'(\d+\s*\*\s*)?time\.(Second|Minute|Hour|Millisecond)'),
        }

        go_files = list(self.repo_root.rglob('*.go'))
        # Filter out vendor, test files for some patterns
        go_files = [f for f in go_files if 'vendor' not in str(f)]

        for go_file in go_files:
            try:
                with open(go_file, 'r', encoding='utf-8') as f:
                    content = f.read()
                    rel_path = go_file.relative_to(self.repo_root)

                    # Find viper defaults
                    for match in patterns['viper_default'].finditer(content):
                        var_name = match.group(1)
                        default_val = match.group(2)
                        self.results['viper_defaults'][var_name] = {
                            'value': default_val,
                            'file': str(rel_path),
                        }

                    # Find viper lookups
                    for match in patterns['viper_get'].finditer(content):
                        var_name = match.group(1)
                        line_num = content[:match.start()].count('\n') + 1
                        self.results['viper_lookups'][var_name].append({
                            'file': str(rel_path),
                            'line': line_num,
                        })

                    # Find os.Getenv lookups
                    for match in patterns['os_getenv'].finditer(content):
                        var_name = match.group(1)
                        line_num = content[:match.start()].count('\n') + 1
                        self.results['env_lookups'][var_name].append({
                            'file': str(rel_path),
                            'line': line_num,
                        })

                    # Find hardcoded URLs (non-test files)
                    if '_test.go' not in str(go_file):
                        for match in patterns['url_pattern'].finditer(content):
                            line_num = content[:match.start()].count('\n') + 1
                            # Skip if it's a comment or in a string that looks like documentation
                            line_start = content.rfind('\n', 0, match.start()) + 1
                            line = content[line_start:match.end()]
                            if not line.strip().startswith('//'):
                                self.results['hardcoded_urls'].append({
                                    'file': str(rel_path),
                                    'line': line_num,
                                    'url': match.group(0),
                                })
            except Exception as e:
                print(f"  ⚠️  Error reading {go_file}: {e}")

        print(f"✓ Analyzed {len(go_files)} Go files")

    def identify_gaps(self):
        """Identify variables used without defaults."""
        all_used = set(self.results['viper_lookups'].keys()) | set(self.results['env_lookups'].keys())
        has_default = set(self.results['viper_defaults'].keys()) | self.results['env_vars']

        self.results['missing_defaults'] = all_used - has_default

        print(f"✓ Found {len(self.results['missing_defaults'])} variables without defaults")

    def generate_report(self, output_dir: Path):
        """Generate structured analysis report."""
        output_dir.mkdir(parents=True, exist_ok=True)

        # Save raw data as JSON
        json_file = output_dir / 'config_analysis.json'
        json_data = {
            'env_vars': sorted(list(self.results['env_vars'])),
            'viper_defaults': self.results['viper_defaults'],
            'viper_lookups': dict(self.results['viper_lookups']),
            'env_lookups': dict(self.results['env_lookups']),
            'hardcoded_urls': self.results['hardcoded_urls'],
            'missing_defaults': sorted(list(self.results['missing_defaults'])),
        }

        with open(json_file, 'w') as f:
            json.dump(json_data, f, indent=2)

        print(f"✓ Saved JSON report to {json_file}")

        # Generate markdown report
        md_file = output_dir / 'config_analysis_report.md'
        with open(md_file, 'w') as f:
            f.write("# Configuration Analysis Report\n\n")
            f.write(f"Repository: `{self.repo_root}`\n\n")

            f.write("## Summary Statistics\n\n")
            f.write(f"- **Variables in .env**: {len(self.results['env_vars'])}\n")
            f.write(f"- **Viper defaults defined**: {len(self.results['viper_defaults'])}\n")
            f.write(f"- **Viper lookups**: {len(self.results['viper_lookups'])} unique variables\n")
            f.write(f"- **os.Getenv lookups**: {len(self.results['env_lookups'])} unique variables\n")
            f.write(f"- **Hardcoded URLs found**: {len(self.results['hardcoded_urls'])}\n")
            f.write(f"- **Missing defaults**: {len(self.results['missing_defaults'])}\n\n")

            f.write("## Variables Without Defaults\n\n")
            if self.results['missing_defaults']:
                f.write("These variables are used but have no default value defined:\n\n")
                for var in sorted(self.results['missing_defaults']):
                    f.write(f"- `{var}`\n")
                    if var in self.results['viper_lookups']:
                        f.write(f"  - Used in: {len(self.results['viper_lookups'][var])} locations\n")
                    if var in self.results['env_lookups']:
                        f.write(f"  - Used in: {len(self.results['env_lookups'][var])} locations\n")
                f.write("\n")
            else:
                f.write("✅ All used variables have defaults!\n\n")

            f.write("## Hardcoded URLs (Top 20)\n\n")
            f.write("These should be replaced with configuration variables:\n\n")
            f.write("| File | Line | URL |\n")
            f.write("|------|------|-----|\n")
            for url_info in sorted(self.results['hardcoded_urls'], key=lambda x: x['file'])[:20]:
                f.write(f"| `{url_info['file']}` | {url_info['line']} | `{url_info['url']}` |\n")
            f.write("\n")

            f.write("## Most Used Configuration Variables\n\n")
            usage_counts = []
            for var, locs in self.results['viper_lookups'].items():
                usage_counts.append((var, len(locs)))
            for var, locs in self.results['env_lookups'].items():
                usage_counts.append((var, len(locs)))

            usage_counts.sort(key=lambda x: x[1], reverse=True)

            f.write("| Variable | Usage Count |\n")
            f.write("|----------|-------------|\n")
            for var, count in usage_counts[:20]:
                f.write(f"| `{var}` | {count} |\n")
            f.write("\n")

            f.write("## Configuration Coverage Analysis\n\n")
            total_vars = len(self.results['env_vars'])
            with_defaults = len(self.results['viper_defaults'])
            coverage = (with_defaults / total_vars * 100) if total_vars > 0 else 0
            f.write(f"- **Coverage**: {coverage:.1f}% ({with_defaults}/{total_vars})\n")
            f.write(f"- **Viper-managed**: {len(self.results['viper_lookups'])} variables\n")
            f.write(f"- **Direct os.Getenv**: {len(self.results['env_lookups'])} variables\n\n")

            f.write("### Recommendation\n\n")
            if coverage < 80:
                f.write("⚠️  **Low coverage detected!** Consider adding Viper defaults for more variables.\n\n")
            elif coverage < 95:
                f.write("✓ Good coverage, but room for improvement.\n\n")
            else:
                f.write("✅ Excellent configuration coverage!\n\n")

        print(f"✓ Saved markdown report to {md_file}")

        # Generate actionable todo list
        todo_file = output_dir / 'config_refactoring_todos.md'
        with open(todo_file, 'w') as f:
            f.write("# Configuration Refactoring TODO List\n\n")
            f.write("Generated from automated analysis.\n\n")

            f.write("## Priority 1: Add Missing Defaults\n\n")
            for var in sorted(self.results['missing_defaults']):
                f.write(f"- [ ] Add default for `{var}` in `pkg/config/env.go`\n")
            f.write("\n")

            f.write("## Priority 2: Replace Hardcoded URLs\n\n")
            url_files = defaultdict(list)
            for url_info in self.results['hardcoded_urls']:
                url_files[url_info['file']].append(url_info)

            for file_path in sorted(url_files.keys())[:10]:
                f.write(f"- [ ] Fix hardcoded URLs in `{file_path}`\n")
                for url_info in url_files[file_path][:3]:
                    f.write(f"  - Line {url_info['line']}: `{url_info['url']}`\n")
            f.write("\n")

        print(f"✓ Saved TODO list to {todo_file}")

def main():
    parser = argparse.ArgumentParser(description='Analyze configuration usage in codebase')
    parser.add_argument('--repo-root', default='.', help='Repository root directory')
    parser.add_argument('--output-dir', default='docs/analysis', help='Output directory for reports')

    args = parser.parse_args()

    print("🔬 Configuration Usage Analyzer\n")

    analyzer = ConfigAnalyzer(args.repo_root)

    print("Step 1: Analyzing .env file...")
    analyzer.analyze_env_file()

    print("\nStep 2: Analyzing Go source files...")
    analyzer.analyze_go_files()

    print("\nStep 3: Identifying gaps...")
    analyzer.identify_gaps()

    print("\nStep 4: Generating reports...")
    analyzer.generate_report(Path(args.output_dir))

    print("\n✅ Analysis complete!")

if __name__ == '__main__':
    main()
