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


if __name__ == "__main__":
    patch_sitecustomize()
    patch_tinygrad()
