import argparse
from pathlib import Path
from optimum.exporters.onnx import main_export

def export_onnx(model_path, output_dir):
    print(f"Exporting {model_path} to {output_dir} using optimum...")
    main_export(
        model_name_or_path=model_path,
        output=Path(output_dir),
        task="text-generation-with-past",
        device="cpu",
        no_post_process=False,
    )
    print("Export complete.")

if __name__ == "__main__":
    parser = argparse.ArgumentParser(description="Export HF model to ONNX using Optimum")
    parser.add_argument("--model_path", type=str, required=True, help="Path to the model or HF model ID")
    parser.add_argument("--output", type=str, required=True, help="Output ONNX directory")
    args = parser.parse_args()

    export_onnx(args.model_path, args.output)
