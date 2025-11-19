"""Gradio front-end for Depth Anything 3 running on AMD ROCm."""

from __future__ import annotations

import os
import pathlib
import threading
import time
import types
from typing import Any

import cv2
import gradio as gr
import numpy as np
import torch
from huggingface_hub import snapshot_download
from PIL import Image

from depth_anything_3.api import DepthAnything3


def _ensure_fake_xformers() -> None:
    """Provide a lightweight xformers stub when ROCm wheels are unavailable."""

    disable_flag = os.getenv("DA3_DISABLE_XFORMERS", "1")
    if disable_flag not in ("1", "true", "True"):
        return

    try:
        import xformers  # type: ignore  # noqa: F401

        return
    except ModuleNotFoundError:
        pass

    fake_module = types.ModuleType("xformers")
    fake_ops = types.ModuleType("xformers.ops")

    class _Identity(torch.nn.Module):
        def forward(self, tensor: torch.Tensor, *args: Any, **kwargs: Any) -> torch.Tensor:  # noqa: D401
            return tensor

    def _identity_fn(*args: Any, **kwargs: Any) -> Any:
        return args[0] if args else None

    fake_ops.SwiGLU = _Identity
    fake_ops.MemoryEfficientAttention = _Identity
    fake_ops.flash_attention = _identity_fn
    fake_ops.memory_efficient_attention = _identity_fn

    fake_module.ops = fake_ops  # type: ignore[attr-defined]

    import sys

    sys.modules["xformers"] = fake_module
    sys.modules["xformers.ops"] = fake_ops


_ensure_fake_xformers()

torch.backends.cuda.matmul.allow_tf32 = True
torch.backends.cudnn.allow_tf32 = True

HF_TOKEN = (
    os.getenv("HF_TOKEN")
    or os.getenv("HUGGINGFACEHUB_API_TOKEN")
    or os.getenv("HUGGINGFACE_API_TOKEN")
)

MODEL_ID = os.getenv("DA3_MODEL_ID", "depth-anything/DA3-Base")
MODEL_REVISION = os.getenv("DA3_MODEL_REVISION")
MODEL_PATH = os.getenv("MODEL_PATH", "/models")
DATA_ROOT = pathlib.Path(os.getenv("DATA_ROOT", "/data"))
OUTPUT_PATH = pathlib.Path(os.getenv("OUTPUT_PATH", DATA_ROOT / "outputs"))
UPLOAD_PATH = pathlib.Path(os.getenv("UPLOAD_PATH", DATA_ROOT / "uploads"))
PROCESS_RES = int(os.getenv("DA3_PROCESS_RES", "504"))
PROCESS_RES_METHOD = os.getenv("DA3_PROCESS_RES_METHOD", "upper_bound_resize")
ALIGN_TO_INPUT = os.getenv("DA3_ALIGN_TO_INPUT", "1") not in ("0", "false", "False")
DOWNLOAD_ON_START = os.getenv("DA3_DOWNLOAD_ON_START", "1") not in ("0", "false", "False")

OUTPUT_PATH.mkdir(parents=True, exist_ok=True)
UPLOAD_PATH.mkdir(parents=True, exist_ok=True)

device = torch.device("cuda" if torch.cuda.is_available() else "cpu")
torch.set_float32_matmul_precision("medium")


def _download_model() -> str:
    repo_name = MODEL_ID.replace("/", "-")
    local_dir = pathlib.Path(MODEL_PATH) / repo_name
    if DOWNLOAD_ON_START:
        snapshot_download(
            repo_id=MODEL_ID,
            revision=MODEL_REVISION,
            local_dir=str(local_dir),
            local_dir_use_symlinks=False,
            token=HF_TOKEN,
        )
    return str(local_dir if local_dir.exists() else MODEL_ID)


MODEL_SOURCE = _download_model()
MODEL_LOCK = threading.Lock()


def _load_model() -> DepthAnything3:
    with MODEL_LOCK:
        model = DepthAnything3.from_pretrained(MODEL_SOURCE)
        model = model.to(device)
        model.eval()
        return model


MODEL = _load_model()


def _normalize_depth(depth: np.ndarray) -> np.ndarray:
    if depth.size == 0:
        return depth
    depth_min = float(depth.min())
    depth_max = float(depth.max())
    if depth_max - depth_min < 1e-6:
        return np.zeros_like(depth)
    normalized = (depth - depth_min) / (depth_max - depth_min)
    normalized = (normalized * 255).astype(np.uint8)
    return cv2.applyColorMap(normalized, cv2.COLORMAP_INFERNO)


def _infer(image: np.ndarray, process_res: int, process_method: str):
    input_list = [Image.fromarray(image)]
    prediction = MODEL.inference(
        input_list,
        process_res=process_res,
        process_res_method=process_method,
        align_to_input_ext_scale=ALIGN_TO_INPUT,
    )
    depth_map = prediction.depth[0]
    processed_image = prediction.processed_images[0]
    conf_map = prediction.conf[0] if hasattr(prediction, "conf") else None
    return processed_image, depth_map, conf_map


def run_inference(image: np.ndarray, process_res: int, process_method: str):
    if image is None:
        raise gr.Error("Please upload an image to continue.")

    if image.dtype != np.uint8:
        image = (np.clip(image, 0, 1) * 255).astype(np.uint8)

    start = time.time()
    processed_image, depth_map, conf_map = _infer(image, process_res, process_method)
    depth_vis = _normalize_depth(depth_map)
    duration = time.time() - start

    metadata = {
        "model_id": MODEL_ID,
        "process_res": process_res,
        "process_method": process_method,
        "device": str(device),
        "duration_sec": round(duration, 2),
    }

    output_payload = {
        "depth_viz": depth_vis,
        "processed_image": processed_image,
        "confidence": _normalize_depth(conf_map) if conf_map is not None else None,
        "metadata": metadata,
    }

    return output_payload


with gr.Blocks(title="Depth Anything 3 - Fluxibri", css="footer {display: none}") as demo:
    gr.Markdown("# 🌊 Depth Anything 3 (ROCm)")
    gr.Markdown("Upload an image to generate a spatially consistent depth map using DA3.")

    with gr.Row():
        with gr.Column():
            input_image = gr.Image(label="Input Image", type="numpy")
            process_res_slider = gr.Slider(
                minimum=384,
                maximum=1024,
                step=8,
                value=PROCESS_RES,
                label="Processing Resolution",
            )
            process_method = gr.Dropdown(
                ["upper_bound_resize", "lower_bound_resize", "center_crop"],
                value=PROCESS_RES_METHOD,
                label="Resize Strategy",
            )
            submit_btn = gr.Button("Generate Depth", variant="primary")

        with gr.Column():
            depth_output = gr.Image(label="Depth Map", height=400)
            preview_image = gr.Image(label="Processed Input", height=400)
            confidence_output = gr.Image(label="Confidence", height=400)
            metadata_json = gr.JSON(label="Metadata")

    def _predict(image, res, method):
        result = run_inference(image, int(res), method)
        return (
            result["depth_viz"],
            result["processed_image"],
            result["confidence"],
            result["metadata"],
        )

    submit_btn.click(
        _predict,
        inputs=[input_image, process_res_slider, process_method],
        outputs=[depth_output, preview_image, confidence_output, metadata_json],
        api_name="predict",
    )

demo.queue(default_concurrency_limit=1)


if __name__ == "__main__":
    demo.launch(
        server_name=os.getenv("GRADIO_SERVER_NAME", "0.0.0.0"),
        server_port=int(os.getenv("GRADIO_SERVER_PORT", "7860")),
        share=False,
    )
