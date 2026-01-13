#!/usr/bin/env python3
"""
Generate Feature Comparison Matrix from YAML
Outputs: Markdown table, HTML, CSV for different use cases
Author: Fluxibri Core Team
Date: 2026-01-05

Usage:
    python scripts/generate-feature-matrix.py --format markdown > FEATURE_COMPARISON.md
    python scripts/generate-feature-matrix.py --format html > feature-matrix.html
    python scripts/generate-feature-matrix.py --format csv > feature-matrix.csv
"""

import yaml
import sys
import argparse
from pathlib import Path

def load_matrix(yaml_path="docs/3_reference/FEATURE_MATRIX.yaml"):
    """Load feature matrix from YAML"""
    with open(yaml_path, 'r') as f:
        return yaml.safe_load(f)

def status_emoji(status):
    """Convert status to emoji"""
    emoji_map = {
        'implemented': '✅',
        'planned': '🔄',
        'experimental': '🧪',
        'partial': '⚠️',
        'not_supported': '❌',
        'not_applicable': 'N/A'
    }
    return emoji_map.get(status, '❓')

def generate_markdown(matrix):
    """Generate Markdown table"""
    output = []
    output.append("# Fluxibri Feature Comparison Matrix\n")
    output.append(f"**Updated:** {matrix['metadata']['last_updated']}\n")
    output.append("**Competitors:** Ollama, KubeAI, vLLM, AWS SageMaker\n")
    output.append("\n---\n")
    
    # Summary table (key differentiators)
    output.append("\n## 🎯 Unique Differentiators\n")
    output.append("| Feature | Fluxibri | Ollama | KubeAI | vLLM | SageMaker | Impact |\n")
    output.append("|---------|----------|--------|--------|------|-----------|--------|\n")
    
    for diff in matrix['summary']['unique_differentiators']:
        feature_key = diff['feature'].lower().replace(' ', '_').replace('-', '_')
        # Find feature in categories
        feature_data = None
        for cat_key, category in matrix['features'].items():
            for feat_key, feat in category['features'].items():
                if feature_key in feat_key or feat_key in feature_key:
                    feature_data = feat
                    break
            if feature_data:
                break
        
        if feature_data:
            row = f"| {diff['feature']} "
            for competitor in ['fluxibri', 'ollama', 'kubeai', 'vllm', 'sagemaker']:
                status = feature_data[competitor]['status']
                emoji = status_emoji(status)
                row += f"| {emoji} "
            row += f"| {diff['impact'].upper()} |\n"
            output.append(row)
    
    # Full feature matrix by category
    output.append("\n---\n")
    output.append("\n## 📊 Full Feature Matrix\n")
    
    for cat_key, category in matrix['features'].items():
        output.append(f"\n### {category['category']} (Weight: {category['weight'].upper()})\n")
        output.append("| Feature | Fluxibri | Ollama | KubeAI | vLLM | SageMaker |\n")
        output.append("|---------|----------|--------|--------|------|-----------||\n")
        
        for feat_key, feature in category['features'].items():
            row = f"| **{feature['name']}** "
            for competitor in ['fluxibri', 'ollama', 'kubeai', 'vllm', 'sagemaker']:
                data = feature[competitor]
                emoji = status_emoji(data['status'])
                notes = data.get('notes', '')
                if len(notes) > 40:
                    notes = notes[:37] + "..."
                row += f"| {emoji} {notes} "
            row += "|\n"
            output.append(row)
    
    # Competitive positioning
    output.append("\n---\n")
    output.append("\n## 🎯 Competitive Positioning\n")
    for competitor, positioning in matrix['summary']['competitive_positioning'].items():
        output.append(f"- **{competitor.replace('vs_', '').upper()}:** {positioning}\n")
    
    # Target segments
    output.append("\n## 🎯 Target Market Segments\n")
    for segment in matrix['summary']['target_segments']:
        output.append(f"\n### {segment['segment']}\n")
        output.append(f"- **Fit:** {segment['fit'].upper()}\n")
        output.append(f"- **Reason:** {segment['reason']}\n")
    
    # Market opportunity
    output.append("\n## 💰 Market Opportunity\n")
    opp = matrix['summary']['market_opportunity']
    output.append(f"- **TAM:** {opp['tam']}\n")
    output.append(f"- **SAM:** {opp['sam']}\n")
    output.append(f"- **SOM 2026:** {opp['som_2026']}\n")
    output.append(f"- **Fluxibri Share 2030:** {opp['fluxibri_share_2030']}\n")
    
    return ''.join(output)

def generate_html(matrix):
    """Generate HTML table"""
    # Simplified HTML generation for README embeds
    output = []
    output.append('<table>\n')
    output.append('  <tr><th>Feature</th><th>Fluxibri</th><th>Ollama</th><th>KubeAI</th><th>vLLM</th><th>SageMaker</th></tr>\n')
    
    for cat_key, category in matrix['features'].items():
        output.append(f'  <tr><td colspan="6"><strong>{category["category"]}</strong></td></tr>\n')
        for feat_key, feature in category['features'].items():
            output.append('  <tr>\n')
            output.append(f'    <td>{feature["name"]}</td>\n')
            for competitor in ['fluxibri', 'ollama', 'kubeai', 'vllm', 'sagemaker']:
                data = feature[competitor]
                emoji = status_emoji(data['status'])
                output.append(f'    <td>{emoji}</td>\n')
            output.append('  </tr>\n')
    
    output.append('</table>\n')
    return ''.join(output)

def generate_csv(matrix):
    """Generate CSV"""
    import csv
    import io
    
    output = io.StringIO()
    writer = csv.writer(output)
    
    # Header
    writer.writerow(['Category', 'Feature', 'Fluxibri', 'Ollama', 'KubeAI', 'vLLM', 'SageMaker'])
    
    # Data rows
    for cat_key, category in matrix['features'].items():
        for feat_key, feature in category['features'].items():
            row = [category['category'], feature['name']]
            for competitor in ['fluxibri', 'ollama', 'kubeai', 'vllm', 'sagemaker']:
                data = feature[competitor]
                row.append(f"{data['status']} - {data.get('notes', '')}")
            writer.writerow(row)
    
    return output.getvalue()

def main():
    parser = argparse.ArgumentParser(description='Generate feature comparison matrix')
    parser.add_argument('--format', choices=['markdown', 'html', 'csv'], default='markdown',
                       help='Output format (default: markdown)')
    parser.add_argument('--input', default='docs/3_reference/FEATURE_MATRIX.yaml',
                       help='Input YAML file')
    args = parser.parse_args()
    
    matrix = load_matrix(args.input)
    
    if args.format == 'markdown':
        print(generate_markdown(matrix))
    elif args.format == 'html':
        print(generate_html(matrix))
    elif args.format == 'csv':
        print(generate_csv(matrix))

if __name__ == '__main__':
    main()
