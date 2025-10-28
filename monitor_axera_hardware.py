#!/usr/bin/env python3
"""
Real-time Axera NPU Hardware Monitor

Run this in a separate terminal while running inference tests:

    ./monitor_axera_hardware.py

Shows:
- NPU Utilization (real-time graph)
- Memory Usage (allocated vs total)
- Temperature
- Power consumption
- System CPU load
- Comparison to baseline
"""

import subprocess
import time
import sys
import os
from datetime import datetime
from collections import deque
from pathlib import Path

# Try to import rich for fancy terminal UI
try:
    from rich.console import Console
    from rich.table import Table
    from rich.panel import Panel
    from rich.progress import Progress, SpinnerColumn, BarColumn, TextColumn
    from rich.live import Live
    from rich.layout import Layout
    HAS_RICH = True
except ImportError:
    HAS_RICH = False


class AxeraHardwareMonitor:
    """Monitor Axera hardware in real-time."""
    
    def __init__(self, history_size: int = 60):
        self.history_size = history_size
        self.history = deque(maxlen=history_size)
        self.start_time = time.time()
        
        if HAS_RICH:
            self.console = Console()
        else:
            self.console = None
    
    def _parse_axcl_smi(self) -> dict:
        """Parse axcl-smi output."""
        try:
            result = subprocess.run(
                ["axcl-smi"],
                capture_output=True,
                text=True,
                timeout=2
            )
            
            if result.returncode != 0:
                return {}
            
            data = {
                'npu_util': 0,
                'mem_used': 0,
                'mem_total': 945,  # Default
                'temp': 0,
                'power': 0,
            }
            
            lines = result.stdout.split('\n')
            
            for line in lines:
                # Memory parsing
                if 'MiB' in line and '/' in line:
                    try:
                        parts = line.split('/')
                        if len(parts) >= 2:
                            used = int(parts[0].strip().split()[-1])
                            total = int(parts[1].split()[0].strip())
                            data['mem_used'] = used
                            data['mem_total'] = total
                    except:
                        pass
                
                # Utilization parsing
                if '%' in line:
                    try:
                        tokens = [t.strip() for t in line.split() if '%' in t]
                        if len(tokens) >= 1:
                            val = int(tokens[-1].replace('%', ''))
                            data['npu_util'] = max(0, min(100, val))
                    except:
                        pass
                
                # Temperature
                if 'C' in line and ('°C' in line or line.count('C') >= 1):
                    try:
                        for token in line.split():
                            if 'C' in token and any(c.isdigit() for c in token):
                                temp_str = token.replace('°C', '').replace('C', '')
                                temp_val = float(temp_str)
                                if 0 < temp_val < 120:
                                    data['temp'] = temp_val
                                    break
                    except:
                        pass
            
            return data
        
        except Exception as e:
            print(f"Error parsing axcl-smi: {e}", file=sys.stderr)
            return {}
    
    def _get_cpu_stats(self) -> dict:
        """Get CPU usage."""
        try:
            result = subprocess.run(
                ["top", "-bn1"],
                capture_output=True,
                text=True,
                timeout=2
            )
            
            for line in result.stdout.split('\n'):
                if 'Cpu(s)' in line:
                    try:
                        # Format: "Cpu(s):  2.5%us,  1.2%sy,  0.0%ni, 96.3%id"
                        us = float(line.split()[1].replace('%us,', ''))
                        sy = float(line.split()[3].replace('%sy,', ''))
                        return {'cpu_util': us + sy}
                    except:
                        pass
            
            return {'cpu_util': 0}
        except:
            return {'cpu_util': 0}
    
    def _format_bar(self, value: float, max_val: float = 100, width: int = 30) -> str:
        """ASCII progress bar."""
        filled = int((value / max_val) * width)
        bar = '█' * filled + '░' * (width - filled)
        return f"[{bar}] {value:.1f}%"
    
    def _format_graph(self, values: list, height: int = 5, width: int = 40) -> str:
        """ASCII line graph."""
        if not values or len(values) < 2:
            return "░" * width
        
        min_val = min(values)
        max_val = max(values)
        range_val = max_val - min_val if max_val > min_val else 1
        
        # Scale to height
        scaled = []
        for v in values:
            scaled_val = int(((v - min_val) / range_val) * (height - 1))
            scaled.append(max(0, min(height - 1, scaled_val)))
        
        # Draw graph line by line
        graph = []
        for line_idx in range(height - 1, -1, -1):
            line = ""
            for val_idx, sv in enumerate(scaled):
                if sv == line_idx:
                    line += "●"
                elif sv > line_idx:
                    line += "│"
                else:
                    line += " "
                
                # Add spacing
                if val_idx % 5 == 0:
                    line += " "
            
            graph.append(line)
        
        return "\n".join(graph)
    
    def display_rich(self, data: dict, cpu_data: dict, elapsed: float):
        """Display with rich formatting."""
        
        layout = Layout()
        layout.split_column(
            Layout(name="header", size=3),
            Layout(name="main"),
            Layout(name="footer", size=2)
        )
        
        # Header
        header_text = f"⚡ AXERA NPU MONITOR | {datetime.now().strftime('%H:%M:%S')} | Elapsed: {elapsed:.0f}s"
        layout["header"].update(Panel(header_text, style="bold cyan"))
        
        # Main metrics
        table = Table(show_header=False, box=None, padding=(0, 2))
        
        mem_util = (data.get('mem_used', 0) / data.get('mem_total', 1)) * 100
        npu_util = data.get('npu_util', 0)
        cpu_util = cpu_data.get('cpu_util', 0)
        
        table.add_row(
            "NPU Utilization",
            self._format_bar(npu_util, 100, 30),
            f"{npu_util:.0f}%"
        )
        
        table.add_row(
            "Memory Usage",
            self._format_bar(mem_util, 100, 30),
            f"{data.get('mem_used', 0)}/{data.get('mem_total', 0)} MiB"
        )
        
        table.add_row(
            "CPU Usage",
            self._format_bar(cpu_util, 100, 30),
            f"{cpu_util:.1f}%"
        )
        
        table.add_row(
            "Temperature",
            "🌡️ " + ("█" * int(data.get('temp', 0) / 10)),
            f"{data.get('temp', 0):.0f}°C"
        )
        
        layout["main"].update(Panel(table, title="Hardware Status"))
        
        # Footer
        footer = "Press Ctrl+C to stop monitoring"
        layout["footer"].update(Panel(footer, style="dim"))
        
        self.console.print(layout)
    
    def display_simple(self, data: dict, cpu_data: dict, elapsed: float):
        """Display without rich."""
        
        os.system('clear' if os.name == 'posix' else 'cls')
        
        print("\n" + "=" * 70)
        print(f"  AXERA NPU MONITOR | {datetime.now().strftime('%H:%M:%S')} | Elapsed: {elapsed:.0f}s")
        print("=" * 70)
        
        # Metrics
        npu_util = data.get('npu_util', 0)
        mem_util = (data.get('mem_used', 0) / data.get('mem_total', 1)) * 100
        cpu_util = cpu_data.get('cpu_util', 0)
        temp = data.get('temp', 0)
        
        print(f"\n  NPU Utilization:    {npu_util:>6.1f}%  " + self._format_bar(npu_util))
        print(f"  Memory Usage:       {mem_util:>6.1f}%  ({data.get('mem_used', 0)}/{data.get('mem_total', 0)} MiB)")
        print(f"  CPU Usage:          {cpu_util:>6.1f}%  " + self._format_bar(cpu_util))
        print(f"  Temperature:        {temp:>6.1f}°C")
        
        # Status indicator
        if npu_util > 50:
            status = "✅ NPU ACTIVE"
        elif npu_util > 10:
            status = "🔶 NPU LOW ACTIVITY"
        elif npu_util > 0:
            status = "⚠️  NPU IDLE"
        else:
            status = "❌ NPU NOT RUNNING"
        
        print(f"\n  Status: {status}")
        
        # Baseline comparison
        baseline_tps = 2.7
        expected_tps = 15
        if npu_util > 50:
            print(f"\n  🎯 Performance Expectations:")
            print(f"     Baseline (CPU):     {baseline_tps:.1f} tok/sec")
            print(f"     With NPU:          {expected_tps:.1f} tok/sec (5-6x speedup)")
        
        print("\n  Press Ctrl+C to stop\n")
        print("=" * 70 + "\n")
    
    def run(self, interval: float = 0.5):
        """Main monitoring loop."""
        try:
            while True:
                data = self._parse_axcl_smi()
                cpu_data = self._get_cpu_stats()
                self.history.append((time.time(), data))
                
                elapsed = time.time() - self.start_time
                
                if HAS_RICH and self.console:
                    # Rich display
                    self.console.clear()
                    self.display_rich(data, cpu_data, elapsed)
                else:
                    # Simple display
                    self.display_simple(data, cpu_data, elapsed)
                
                time.sleep(interval)
        
        except KeyboardInterrupt:
            print("\n✅ Monitor stopped")
            sys.exit(0)
        except Exception as e:
            print(f"\n❌ Error: {e}")
            sys.exit(1)


def main():
    """Main entry point."""
    
    # Check axcl-smi availability
    try:
        subprocess.run(["axcl-smi"], capture_output=True, timeout=2)
    except:
        print("❌ Error: axcl-smi not found")
        print("   Ensure Axera SDK is installed and in PATH")
        sys.exit(1)
    
    print("Starting Axera NPU hardware monitor...")
    print("This monitor will update every 0.5 seconds.")
    print("Open in another terminal while running inference tests.\n")
    
    monitor = AxeraHardwareMonitor()
    monitor.run(interval=0.5)


if __name__ == "__main__":
    main()
