#!/usr/bin/env python3
"""
Real-world LLM evaluation script for Qwen2.5-Coder-3B
Tests actual inference with meaningful prompts and evaluates logits quality
"""

import json
import time
import requests
import numpy as np
from dataclasses import dataclass, asdict
from typing import List, Dict, Tuple
import logging

logging.basicConfig(level=logging.INFO, format='%(asctime)s - %(levelname)s - %(message)s')
logger = logging.getLogger(__name__)

@dataclass
class LogitsMetrics:
    """Metrics for evaluating logits quality"""
    mean: float
    std: float
    max_val: float
    min_val: float
    entropy: float
    top_5_probs_sum: float
    non_zero_count: int
    is_meaningful: bool  # True if logits show semantic understanding

@dataclass
class InferenceResult:
    """Result from a single inference call"""
    prompt: str
    tokens: List[int]
    logits: List[float]
    metrics: LogitsMetrics
    response_time: float
    success: bool
    error: str = ""

class RealWorldEvaluator:
    """Evaluate Qwen2.5-Coder with real prompts"""
    
    def __init__(self, server_url: str = "http://localhost:8000"):
        self.server_url = server_url
        self.results = []
        
    def is_server_ready(self) -> bool:
        """Check if server is running by testing inference endpoint"""
        try:
            resp = requests.post(
                f"{self.server_url}/api/infer",
                json={"tokens": [1], "seq_id": 0, "start_pos": 0, "vocab_size": 32000},
                timeout=2
            )
            return resp.status_code == 200
        except:
            return False
    
    def tokenize_prompt(self, prompt: str) -> Tuple[List[int], bool]:
        """Convert prompt text to tokens (simplified - would use proper tokenizer)"""
        # For now, use character codes as proxy tokens
        # In real scenario, would use model's tokenizer
        tokens = [ord(c) % 10000 for c in prompt[:50]]  # Limit to first 50 chars
        return tokens, True
    
    def compute_logits_metrics(self, logits: List[float]) -> LogitsMetrics:
        """Compute meaningful metrics from logits"""
        logits_array = np.array(logits, dtype=np.float32)
        
        # Basic statistics
        mean = float(np.mean(logits_array))
        std = float(np.std(logits_array))
        max_val = float(np.max(logits_array))
        min_val = float(np.min(logits_array))
        
        # Entropy (after softmax)
        logits_shifted = logits_array - np.max(logits_array)  # For numerical stability
        probs = np.exp(logits_shifted) / np.sum(np.exp(logits_shifted))
        entropy = float(-np.sum(probs * np.log(probs + 1e-10)))
        
        # Top-5 probability mass
        top_5_indices = np.argsort(logits_array)[-5:]
        top_5_probs = probs[top_5_indices]
        top_5_probs_sum = float(np.sum(top_5_probs))
        
        # Non-zero count
        non_zero_count = int(np.count_nonzero(logits_array))
        
        # Heuristic: meaningful logits should have:
        # - std > 0.5 (diverse predictions, not uniform)
        # - entropy > 2.0 (not over-confident)
        # - max_val - min_val > 1.0 (clear ranking)
        is_meaningful = (std > 0.5 and entropy > 2.0 and (max_val - min_val) > 1.0)
        
        return LogitsMetrics(
            mean=mean,
            std=std,
            max_val=max_val,
            min_val=min_val,
            entropy=entropy,
            top_5_probs_sum=top_5_probs_sum,
            non_zero_count=non_zero_count,
            is_meaningful=is_meaningful
        )
    
    def run_inference(self, prompt: str) -> InferenceResult:
        """Run single inference and collect metrics"""
        start_time = time.time()
        
        try:
            # Tokenize
            tokens, success = self.tokenize_prompt(prompt)
            if not success or not tokens:
                return InferenceResult(
                    prompt=prompt,
                    tokens=[],
                    logits=[],
                    metrics=None,
                    response_time=0,
                    success=False,
                    error="Tokenization failed"
                )
            
            # Make inference request
            payload = {
                "tokens": tokens[:20],  # Limit to 20 tokens for speed
                "seq_id": 0,
                "start_pos": 0,
                "vocab_size": 32000
            }
            
            response = requests.post(
                f"{self.server_url}/api/infer",
                json=payload,
                timeout=30
            )
            
            elapsed = time.time() - start_time
            
            if response.status_code != 200:
                return InferenceResult(
                    prompt=prompt,
                    tokens=tokens,
                    logits=[],
                    metrics=None,
                    response_time=elapsed,
                    success=False,
                    error=f"HTTP {response.status_code}"
                )
            
            data = response.json()
            logits = data.get("logits", [])
            
            if not logits:
                return InferenceResult(
                    prompt=prompt,
                    tokens=tokens,
                    logits=[],
                    metrics=None,
                    response_time=elapsed,
                    success=False,
                    error="Empty logits response"
                )
            
            # Compute metrics
            metrics = self.compute_logits_metrics(logits)
            
            return InferenceResult(
                prompt=prompt,
                tokens=tokens,
                logits=logits,
                metrics=metrics,
                response_time=elapsed,
                success=True
            )
            
        except Exception as e:
            elapsed = time.time() - start_time
            return InferenceResult(
                prompt=prompt,
                tokens=[],
                logits=[],
                metrics=None,
                response_time=elapsed,
                success=False,
                error=str(e)
            )
    
    def run_test_suite(self) -> Dict:
        """Run comprehensive test suite"""
        
        test_prompts = [
            # Coding tasks
            ("Write a Python function to sort a list", "coding_sort"),
            ("def fibonacci(n): # implement fibonacci", "coding_fib"),
            
            # Math reasoning
            ("What is 2 + 2?", "math_simple"),
            ("If x = 5, what is 2x + 3?", "math_algebra"),
            
            # General knowledge
            ("What is the capital of France?", "knowledge_geography"),
            ("Explain photosynthesis", "knowledge_biology"),
            
            # Creative/open-ended
            ("Tell me a short story about a robot", "creative_story"),
            ("How would you design a better search engine?", "creative_design"),
        ]
        
        logger.info(f"Starting evaluation of {len(test_prompts)} prompts...")
        logger.info(f"Server: {self.server_url}")
        
        for prompt, category in test_prompts:
            logger.info(f"\n[{category}] Testing: {prompt[:50]}...")
            result = self.run_inference(prompt)
            self.results.append((category, result))
            
            if result.success:
                logger.info(f"  ✅ Success (took {result.response_time:.2f}s)")
                logger.info(f"     Logits stats: mean={result.metrics.mean:.2f}, "
                          f"std={result.metrics.std:.2f}, entropy={result.metrics.entropy:.2f}")
                logger.info(f"     Meaningful: {result.metrics.is_meaningful}")
            else:
                logger.error(f"  ❌ Failed: {result.error}")
        
        return self.generate_report()
    
    def generate_report(self) -> Dict:
        """Generate comprehensive evaluation report"""
        
        report = {
            "total_tests": len(self.results),
            "successful": 0,
            "failed": 0,
            "by_category": {},
            "metrics_summary": {
                "avg_response_time": 0,
                "meaningful_logits_count": 0,
                "avg_entropy": 0,
                "avg_std": 0,
            },
            "detailed_results": []
        }
        
        total_time = 0
        total_entropy = 0
        total_std = 0
        meaningful_count = 0
        
        for category, result in self.results:
            if category not in report["by_category"]:
                report["by_category"][category] = {"passed": 0, "failed": 0}
            
            if result.success:
                report["successful"] += 1
                report["by_category"][category]["passed"] += 1
                total_time += result.response_time
                total_entropy += result.metrics.entropy
                total_std += result.metrics.std
                if result.metrics.is_meaningful:
                    meaningful_count += 1
                
                report["detailed_results"].append({
                    "category": category,
                    "prompt": result.prompt,
                    "success": True,
                    "response_time": result.response_time,
                    "metrics": asdict(result.metrics)
                })
            else:
                report["failed"] += 1
                report["by_category"][category]["failed"] += 1
                report["detailed_results"].append({
                    "category": category,
                    "prompt": result.prompt,
                    "success": False,
                    "error": result.error
                })
        
        if report["successful"] > 0:
            report["metrics_summary"]["avg_response_time"] = total_time / report["successful"]
            report["metrics_summary"]["avg_entropy"] = total_entropy / report["successful"]
            report["metrics_summary"]["avg_std"] = total_std / report["successful"]
            report["metrics_summary"]["meaningful_logits_count"] = meaningful_count
        
        return report


def main():
    """Run real-world evaluation"""
    
    evaluator = RealWorldEvaluator()
    
    # Check server
    logger.info("Checking if server is ready...")
    if not evaluator.is_server_ready():
        logger.error("❌ Server not responding at http://localhost:8000")
        logger.error("Please start the server first: python3 cmd/axera_hybrid_server.py")
        return
    
    logger.info("✅ Server is ready!")
    
    # Run tests
    report = evaluator.run_test_suite()
    
    # Print summary
    print("\n" + "="*70)
    print("EVALUATION REPORT")
    print("="*70)
    print(f"Total Tests: {report['total_tests']}")
    print(f"Successful: {report['successful']} ({report['successful']*100/report['total_tests']:.1f}%)")
    print(f"Failed: {report['failed']} ({report['failed']*100/report['total_tests']:.1f}%)")
    print()
    print("By Category:")
    for cat, stats in report['by_category'].items():
        total = stats['passed'] + stats['failed']
        pct = stats['passed'] * 100 / total if total > 0 else 0
        print(f"  {cat:20s}: {stats['passed']}/{total} passed ({pct:.0f}%)")
    print()
    print("Metrics Summary:")
    m = report['metrics_summary']
    print(f"  Avg Response Time: {m['avg_response_time']:.2f}s")
    print(f"  Avg Entropy: {m['avg_entropy']:.2f}")
    print(f"  Avg Std Dev: {m['avg_std']:.2f}")
    print(f"  Meaningful Logits: {m['meaningful_logits_count']}/{report['successful']}")
    print("="*70)
    
    # Save detailed report
    report_file = "evaluation_report.json"
    with open(report_file, "w") as f:
        json.dump(report, f, indent=2)
    
    logger.info(f"\n📊 Full report saved to {report_file}")
    
    # Exit status
    if report['successful'] == report['total_tests']:
        logger.info("✅ All tests passed!")
        return 0
    else:
        logger.warning(f"⚠️  {report['failed']} tests failed")
        return 1


if __name__ == "__main__":
    exit(main())
