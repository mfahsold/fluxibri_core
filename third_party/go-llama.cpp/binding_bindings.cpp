#include "common.h"
#include "llama.h"
#include <regex>

namespace fluxibri_binding {

struct llama_binding_state {
    llama_context * ctx;
    llama_model   * model;
};

static gpt_params* create_gpt_params(const std::string& fname,
                                     const std::string& lora,
                                     const std::string& lora_base) {
    gpt_params* lparams = new gpt_params;
    lparams->model = fname;
    lparams->lora_base = lora_base;
    lparams->lora_adapter = lora;
    if (lparams->lora_adapter.empty()) {
        lparams->use_mmap = false;
    }
    return lparams;
}

static gpt_params* create_gpt_params_cuda(const std::string& fname) {
    gpt_params* lparams = new gpt_params;
    lparams->model = fname;
    return lparams;
}

void* load_binding_model(const char *fname, int n_ctx, int n_seed,
                         bool memory_f16, bool mlock, bool embeddings,
                         bool mmap, bool low_vram, int n_gpu_layers, int n_batch,
                         const char *maingpu, const char *tensorsplit, bool numa,
                         float rope_freq_base, float rope_freq_scale, bool mul_mat_q,
                         const char *lora, const char *lora_base, bool perplexity) {
    gpt_params *lparams;
#ifdef GGML_USE_CUBLAS
    lparams = create_gpt_params_cuda(fname);
#else
    lparams = create_gpt_params(fname, lora, lora_base);
#endif
    llama_binding_state *state = new llama_binding_state;
    llama_context *ctx;
    llama_model *model;
    lparams->n_ctx = n_ctx;
    lparams->seed = n_seed;
    lparams->memory_f16 = memory_f16;
    lparams->embedding = embeddings;
    lparams->use_mlock = mlock;
    lparams->n_gpu_layers = n_gpu_layers;
    lparams->perplexity = perplexity;
    lparams->use_mmap = mmap;
    lparams->low_vram = low_vram;
    lparams->rope_freq_base = rope_freq_base != 0.0f ? rope_freq_base : 10000.0f;
    lparams->rope_freq_scale = rope_freq_scale != 0.0f ? rope_freq_scale : 1.0f;
    lparams->model = fname;
    if (maingpu && maingpu[0] != '\0') {
        lparams->main_gpu = std::stoi(maingpu);
    }
    if (tensorsplit && tensorsplit[0] != '\0') {
        std::string arg{tensorsplit};
        std::regex rx(R"([,/]+)");
        std::sregex_token_iterator it{arg.begin(), arg.end(), rx, -1}, end;
        std::vector<std::string> parts{it, end};
        for (size_t i = 0; i < LLAMA_MAX_DEVICES; ++i) {
            if (i < parts.size()) {
                lparams->tensor_split[i] = std::stof(parts[i]);
            } else {
                lparams->tensor_split[i] = 0.0f;
            }
        }
    }
    lparams->n_batch = n_batch;
    llama_backend_init(numa);
    std::tie(model, ctx) = llama_init_from_gpt_params(*lparams);
    if (!model) {
        delete state;
        return nullptr;
    }
    state->ctx = ctx;
    state->model = model;
    return state;
}

llama_token llama_sample_token_binding(
       llama_context *ctx,
       llama_context *ctx_guidance,
       llama_grammar *grammar,
       const gpt_params *g_params,
       const std::vector<llama_token> &last_tokens,
       std::vector<llama_token_data> &cands,
       int idx) {
    gpt_params params = *g_params;
    const int n_ctx   = llama_n_ctx(ctx);
    const int n_vocab = llama_n_vocab(ctx);
    const float   temp            = params.temp;
    const int32_t top_k           = params.top_k <= 0 ? n_vocab : params.top_k;
    const float   top_p           = params.top_p;
    const float   tfs_z           = params.tfs_z;
    const float   typical_p       = params.typical_p;
    const int32_t repeat_last_n   = params.repeat_last_n < 0 ? n_ctx : params.repeat_last_n;
    const float   repeat_penalty  = params.repeat_penalty;
    const float   alpha_presence  = params.presence_penalty;
    const float   alpha_frequency = params.frequency_penalty;
    const int     mirostat        = params.mirostat;
    const float   mirostat_tau    = params.mirostat_tau;
    const float   mirostat_eta    = params.mirostat_eta;
    const bool    penalize_nl     = params.penalize_nl;

    llama_token id = 0;
    float * logits = llama_get_logits(ctx) + idx * n_vocab;
    for (auto it = params.logit_bias.begin(); it != params.logit_bias.end(); ++it) {
        logits[it->first] += it->second;
    }
    cands.clear();
    for (llama_token token_id = 0; token_id < n_vocab; token_id++) {
        cands.emplace_back(llama_token_data{token_id, logits[token_id], 0.0f});
    }
    llama_token_data_array cur_p = { cands.data(), cands.size(), false };
    if (ctx_guidance) {
        llama_sample_classifier_free_guidance(ctx, &cur_p, ctx_guidance, params.cfg_scale);
    }
    if (!last_tokens.empty()) {
        const float nl_logit = logits[llama_token_nl(ctx)];
        const int last_n_repeat = std::min(std::min((int)last_tokens.size(), repeat_last_n), n_ctx);
        llama_sample_repetition_penalty(ctx, &cur_p,
                last_tokens.data() + last_tokens.size() - last_n_repeat,
                last_n_repeat, repeat_penalty);
        llama_sample_frequency_and_presence_penalties(ctx, &cur_p,
                last_tokens.data() + last_tokens.size() - last_n_repeat,
                last_n_repeat, alpha_frequency, alpha_presence);
        if (!penalize_nl) {
            for (size_t i = 0; i < cur_p.size; i++) {
                if (cur_p.data[i].id == llama_token_nl(ctx)) {
                    cur_p.data[i].logit = nl_logit;
                    break;
                }
            }
        }
    }
    if (grammar != nullptr) {
        llama_sample_grammar(ctx, &cur_p, grammar);
    }
    if (temp <= 0) {
        id = llama_sample_token_greedy(ctx, &cur_p);
    } else {
        if (mirostat == 1) {
            static float mirostat_mu = 2.0f * mirostat_tau;
            const int mirostat_m = 100;
            llama_sample_temperature(ctx, &cur_p, temp);
            id = llama_sample_token_mirostat(ctx, &cur_p, mirostat_tau, mirostat_eta, mirostat_m, &mirostat_mu);
        } else if (mirostat == 2) {
            static float mirostat_mu = 2.0f * mirostat_tau;
            llama_sample_temperature(ctx, &cur_p, temp);
            id = llama_sample_token_mirostat_v2(ctx, &cur_p, mirostat_tau, mirostat_eta, &mirostat_mu);
        } else {
            llama_sample_top_k      (ctx, &cur_p, top_k, 1);
            llama_sample_tail_free  (ctx, &cur_p, tfs_z, 1);
            llama_sample_typical    (ctx, &cur_p, typical_p, 1);
            llama_sample_top_p      (ctx, &cur_p, top_p, 1);
            llama_sample_temperature(ctx, &cur_p, temp);
            id = llama_sample_token(ctx, &cur_p);
        }
    }
    if (grammar != nullptr) {
        llama_grammar_accept_token(ctx, grammar, id);
    }
    return id;
}

} // namespace fluxibri_binding
