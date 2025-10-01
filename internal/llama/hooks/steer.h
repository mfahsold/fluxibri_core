// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

#ifndef STEER_H
#define STEER_H

#ifdef __cplusplus
extern "C" {
#endif

// Steering configuration for activation intervention
typedef struct {
    int layer_start;    // First layer to apply steering (inclusive)
    int layer_end;      // Last layer to apply steering (inclusive)
    float gain;         // Steering gain/strength α
    float* vec;         // Steering vector v_reason (flattened array)
    int vec_dim;        // Dimension of steering vector
} steer_cfg_t;

// Global steering state
extern steer_cfg_t g_steer_cfg;
extern int g_steer_enabled;

// Initialize steering system
void steer_init(void);

// Set steering configuration
void set_steer_config(steer_cfg_t* cfg);

// Enable/disable steering
void steer_enable(void);
void steer_disable(void);

// Apply steering to hidden state (called from llama.cpp)
// hidden: pointer to hidden state tensor data
// hidden_size: size of hidden dimension
// layer_id: current transformer layer index
void apply_steering(float* hidden, int hidden_size, int layer_id);

// Clean up steering resources
void steer_cleanup(void);

#ifdef __cplusplus
}
#endif

#endif // STEER_H
