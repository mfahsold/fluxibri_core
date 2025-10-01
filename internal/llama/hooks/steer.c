// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

#include "steer.h"
#include <stdlib.h>
#include <string.h>
#include <stdio.h>

// Global steering state
steer_cfg_t g_steer_cfg = {0};
int g_steer_enabled = 0;

// Initialize steering system
void steer_init(void) {
    memset(&g_steer_cfg, 0, sizeof(steer_cfg_t));
    g_steer_enabled = 0;
    fprintf(stderr, "[STEER] Steering system initialized\n");
}

// Set steering configuration
void set_steer_config(steer_cfg_t* cfg) {
    if (cfg == NULL) {
        fprintf(stderr, "[STEER] Warning: NULL config provided\n");
        return;
    }

    // Clean up previous vector if it exists
    if (g_steer_cfg.vec != NULL) {
        free(g_steer_cfg.vec);
    }

    // Copy configuration
    memcpy(&g_steer_cfg, cfg, sizeof(steer_cfg_t));

    // Deep copy the steering vector
    if (cfg->vec != NULL && cfg->vec_dim > 0) {
        g_steer_cfg.vec = malloc(cfg->vec_dim * sizeof(float));
        if (g_steer_cfg.vec == NULL) {
            fprintf(stderr, "[STEER] Error: Failed to allocate steering vector\n");
            memset(&g_steer_cfg, 0, sizeof(steer_cfg_t));
            return;
        }
        memcpy(g_steer_cfg.vec, cfg->vec, cfg->vec_dim * sizeof(float));
    }

    fprintf(stderr, "[STEER] Configuration updated: layers %d-%d, gain %.3f, dim %d\n",
            cfg->layer_start, cfg->layer_end, cfg->gain, cfg->vec_dim);
}

// Enable steering
void steer_enable(void) {
    g_steer_enabled = 1;
    fprintf(stderr, "[STEER] Steering enabled\n");
}

// Disable steering
void steer_disable(void) {
    g_steer_enabled = 0;
    fprintf(stderr, "[STEER] Steering disabled\n");
}

// Apply steering to hidden state
// This function should be called from llama.cpp after MLP output
void apply_steering(float* hidden, int hidden_size, int layer_id) {
    if (!g_steer_enabled) {
        return;
    }

    if (hidden == NULL) {
        return;
    }

    // Check if this layer should be steered
    if (layer_id < g_steer_cfg.layer_start || layer_id > g_steer_cfg.layer_end) {
        return;
    }

    // Validate steering vector
    if (g_steer_cfg.vec == NULL || g_steer_cfg.vec_dim != hidden_size) {
        fprintf(stderr, "[STEER] Warning: Invalid steering vector (dim %d vs hidden %d)\n",
                g_steer_cfg.vec_dim, hidden_size);
        return;
    }

    // Apply steering: hidden = hidden + gain * steering_vector
    const float gain = g_steer_cfg.gain;
    if (gain == 0.0f) {
        return;
    }

    for (int i = 0; i < hidden_size; i++) {
        hidden[i] += gain * g_steer_cfg.vec[i];
    }

    // Debug output for first few applications
    static int debug_count = 0;
    if (debug_count < 3) {
        fprintf(stderr, "[STEER] Applied steering to layer %d (gain %.3f)\n",
                layer_id, gain);
        debug_count++;
    }
}

// Clean up steering resources
void steer_cleanup(void) {
    if (g_steer_cfg.vec != NULL) {
        free(g_steer_cfg.vec);
        g_steer_cfg.vec = NULL;
    }
    memset(&g_steer_cfg, 0, sizeof(steer_cfg_t));
    g_steer_enabled = 0;
    fprintf(stderr, "[STEER] Steering system cleaned up\n");
}
