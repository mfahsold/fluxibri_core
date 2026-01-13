from __future__ import annotations

from pathlib import Path
import sysconfig


SITE_PACKAGES = Path(sysconfig.get_paths()["purelib"])


def _append_block(path: Path, marker: str, block: str) -> None:
    if path.exists():
        existing = path.read_text()
    else:
        existing = ""
    if marker in existing:
        return
    if existing and not existing.endswith("\n"):
        existing += "\n"
    path.write_text(existing + block)


def patch_sitecustomize() -> None:
    marker = "Fluxibri LLVM compatibility shim"
    block = f"""
# {marker}
try:
    import llvmlite.binding as llvm
    if hasattr(llvm, "initialize"):
        def _noop():
            return None
        llvm.initialize = _noop
    if not hasattr(llvm, "create_module_pass_manager") and hasattr(llvm, "create_new_module_pass_manager"):
        llvm.create_module_pass_manager = llvm.create_new_module_pass_manager
    if not hasattr(llvm, "create_function_pass_manager") and hasattr(llvm, "create_new_function_pass_manager"):
        llvm.create_function_pass_manager = llvm.create_new_function_pass_manager
except Exception:
    pass
"""
    _append_block(SITE_PACKAGES / "sitecustomize.py", marker, block)


def patch_tinygrad() -> None:
    marker = "Fluxibri tinygrad LLVM pass-manager fallback"
    target = SITE_PACKAGES / "tinygrad" / "runtime" / "ops_llvm.py"
    if not target.exists():
        return
    block = f"""

# {marker}: tolerate newer llvmlite pass manager APIs.
class _NoOpPassManager:
    def run(self, mod):
        return None


def _patched_init(self, dev: LLVMDevice, opt: bool = False):
    self.dev = dev
    optimizer = None
    try:
        optimizer = llvm.create_module_pass_manager()
        try:
            self.dev.target_machine.add_analysis_passes(optimizer)
        except Exception:
            optimizer = _NoOpPassManager()
        if opt and hasattr(llvm, "create_pass_manager_builder"):
            try:
                with llvm.create_pass_manager_builder() as builder:
                    builder.opt_level = 3
                    builder.size_level = 0
                    builder.loop_vectorize = True
                    builder.slp_vectorize = True
                    builder.populate(optimizer)
            except Exception:
                optimizer = _NoOpPassManager()
    except Exception:
        optimizer = _NoOpPassManager()
    self.optimizer = optimizer
    Compiler.__init__(self, "compile_llvm_opt" if opt else "compile_llvm")


LLVMCompiler.__init__ = _patched_init
LLVMCompiler._fluxibri_patched = True
"""
    _append_block(target, marker, block)


def patch_tinygrad_clang() -> None:
    marker = "Fluxibri tinygrad clang aarch64 flags"
    target = SITE_PACKAGES / "tinygrad" / "runtime" / "ops_clang.py"
    if not target.exists():
        return
    block = f"""

# {marker}: avoid -march=native on arm64/aarch64 clang.
try:
    import platform as _platform
    if _platform.machine() in ("aarch64", "arm64"):
        _orig_clang_init = ClangCompiler.__init__

        def _patched_clang_init(self, cachekey="compile_clang", args=None, objdump_tool="objdump"):
            # Default to no -march on arm; clang doesn't accept -march=native here.
            if args is None:
                args = []
            _orig_clang_init(self, cachekey=cachekey, args=args, objdump_tool=objdump_tool)

        ClangCompiler.__init__ = _patched_clang_init

        def _patched_clangjit_compile(self, src: str) -> bytes:
            target = 'x86_64' if sys.platform == 'win32' else _platform.machine()
            args = [f'--target={{target}}-none-unknown-elf', '-O2', '-fPIC', '-ffreestanding', '-fno-math-errno', '-nostdlib']
            arch_args = ['-ffixed-x18'] if _platform.machine() == 'arm64' else []
            obj = subprocess.check_output(['clang', '-c', '-x', 'c', *args, *arch_args, '-', '-o', '-'], input=src.encode('utf-8'))
            return jit_loader(obj)

        ClangJITCompiler.compile = _patched_clangjit_compile
except Exception:
    pass
"""
    _append_block(target, marker, block)


def patch_exo_device_capabilities() -> None:
    marker = "Fluxibri Exo nvml fallback"
    block = f"""
# {marker}: fall back to CPU capabilities when NVML is missing.
try:
    import exo.topology.device_capabilities as _dc
    _orig_linux_device_capabilities = _dc.linux_device_capabilities

    async def _patched_linux_device_capabilities():
        try:
            return await _orig_linux_device_capabilities()
        except Exception as e:
            if "nvml" in str(e).lower() or e.__class__.__name__.startswith("NVMLError"):
                import psutil
                from tinygrad import Device
                return _dc.DeviceCapabilities(
                    model=f"Linux Box (Device: {{Device.DEFAULT}})",
                    chip=f"Unknown Chip (Device: {{Device.DEFAULT}})",
                    memory=psutil.virtual_memory().total // 2**20,
                    flops=_dc.DeviceFlops(fp32=0, fp16=0, int8=0),
                )
            raise

    _dc.linux_device_capabilities = _patched_linux_device_capabilities
except Exception:
    pass
"""
    _append_block(SITE_PACKAGES / "sitecustomize.py", marker, block)


if __name__ == "__main__":
    patch_sitecustomize()
    patch_tinygrad()
    patch_tinygrad_clang()
    patch_exo_device_capabilities()
