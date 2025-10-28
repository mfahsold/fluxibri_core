#include <iostream>
#include <cstring>
#include <cstdlib>
#include <stdint.h>

// Include Axera SDK headers (from MSP SDK, not libaxcl_npu.so)
// Path: /home/codeai/ax-llm/build/msp_3.6.2/out/include/
#include "ax_sys_api.h"
#include "ax_engine_api.h"

/**
 * AXERA NPU INITIALIZATION TEST
 * =============================
 *
 * Purpose: Test the CORRECT initialization sequence from official Axera ax-llm
 *
 * Key Discovery:
 * - The Python wrapper was calling libaxcl_npu.so which only has AXCL_* symbols
 * - But the actual initialization uses libax_sys.so + libax_engine.so from MSP SDK
 * - The correct sequence is:
 *   1. AX_SYS_Init()
 *   2. Setup AX_ENGINE_NPU_ATTR_T with eHardMode = AX_ENGINE_VIRTUAL_NPU_DISABLE
 *   3. AX_ENGINE_Init(&npu_attr)
 *
 * Compilation:
 *  g++ -o axera_init_test axera_init_test.cpp \
 *    -I/home/codeai/ax-llm/build/msp_3.6.2/out/include \
 *    -L/home/codeai/ax-llm/build/msp_3.6.2/out/lib \
 *    -lax_sys -lax_engine -Wl,-rpath,/home/codeai/ax-llm/build/msp_3.6.2/out/lib
 */

int main()
{
    std::cout << "════════════════════════════════════════════════════════════" << std::endl;
    std::cout << "AXERA NPU DEVICE INITIALIZATION TEST (CORRECTED)" << std::endl;
    std::cout << "════════════════════════════════════════════════════════════" << std::endl;

    AX_S32 ret = 0;

    // ===== STEP 1: System Initialization =====
    std::cout << "\n[1/3] Calling AX_SYS_Init()..." << std::endl;
    ret = AX_SYS_Init();
    if (ret != 0)
    {
        std::cerr << "❌ ERROR: AX_SYS_Init() failed with code " << ret << std::endl;
        return 1;
    }
    std::cout << "✅ AX_SYS_Init() = 0 (SUCCESS)" << std::endl;

    // ===== STEP 2: Setup NPU Attributes =====
    std::cout << "\n[2/3] Setting up NPU attributes..." << std::endl;
    AX_ENGINE_NPU_ATTR_T npu_attr;
    std::memset(&npu_attr, 0, sizeof(npu_attr));
    npu_attr.eHardMode = AX_ENGINE_VIRTUAL_NPU_DISABLE;
    std::cout << "✅ NPU attributes configured (eHardMode = DISABLE)" << std::endl;

    // ===== STEP 3: Engine Initialization =====
    std::cout << "\n[3/3] Calling AX_ENGINE_Init(&npu_attr)..." << std::endl;
    ret = AX_ENGINE_Init(&npu_attr);

    if (ret == 0)
    {
        std::cout << "✅ AX_ENGINE_Init() = 0 (SUCCESS)" << std::endl;
        std::cout << "\n════════════════════════════════════════════════════════════" << std::endl;
        std::cout << "✅✅✅ DEVICE INITIALIZATION SUCCESSFUL ✅✅✅" << std::endl;
        std::cout << "════════════════════════════════════════════════════════════" << std::endl;

        // Get version info
        const char *version = AX_ENGINE_GetVersion();
        std::cout << "\nEngine Version: " << (version ? version : "unknown") << std::endl;

        // Deinitialize
        std::cout << "\nCleaning up..." << std::endl;
        ret = AX_ENGINE_Deinit();
        AX_SYS_Deinit();
        std::cout << "✅ Cleanup complete" << std::endl;

        return 0;
    }
    else
    {
        std::cerr << "❌ AX_ENGINE_Init() FAILED with code: " << ret << " (0x"
                  << std::hex << (ret & 0xFFFFFFFF) << std::dec << ")" << std::endl;

        // Decode error
        switch (ret)
        {
        case -0x83: // -131
            std::cerr << "   → Error: DEVICE_NOT_CONNECTED" << std::endl;
            std::cerr << "   → Check: lspci | grep -i axera" << std::endl;
            break;
        case -0x85: // -133
            std::cerr << "   → Error: DEVICE_NOT_ACTIVE" << std::endl;
            std::cerr << "   → Check: dmesg | grep -i axera" << std::endl;
            break;
        default:
            std::cerr << "   → Unknown error code" << std::endl;
        }

        // Cleanup on failure
        AX_SYS_Deinit();
        return 1;
    }
}
