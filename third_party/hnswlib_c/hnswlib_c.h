#ifndef HNSWLIB_C_H
#define HNSWLIB_C_H
#ifdef __cplusplus
extern "C" {
#endif
void* hnsw_new(int dim, int max_elements, int m, int ef_construction);
void hnsw_add(void* index, const float* vector, int id);
void hnsw_search(void* index, const float* vector, int k, int* ids);
void hnsw_free(void* index);
#ifdef __cplusplus
}
#endif
#endif
