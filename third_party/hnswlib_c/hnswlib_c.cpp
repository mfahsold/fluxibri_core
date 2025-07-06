#include "hnswlib_c.h"
#include "hnswlib/hnswlib.h"
using namespace hnswlib;
struct WrapIndex {
    L2Space space;
    HierarchicalNSW<float>* index;
    WrapIndex(int dim, int max_elements, int m, int ef) : space(dim) {
        index = new HierarchicalNSW<float>(&space, max_elements, m, ef);
    }
    ~WrapIndex() { delete index; }
};
extern "C" {
void* hnsw_new(int dim, int max_elements, int m, int ef_construction) {
    return new WrapIndex(dim, max_elements, m, ef_construction);
}
void hnsw_add(void* idx, const float* vector, int id) {
    auto* w = static_cast<WrapIndex*>(idx);
    w->index->addPoint((void*)vector, id);
}
void hnsw_search(void* idx, const float* vector, int k, int* ids) {
    auto* w = static_cast<WrapIndex*>(idx);
    auto res = w->index->searchKnn(vector, k);
    int i = k-1;
    while(!res.empty() && i>=0) {
        ids[i--] = res.top().second;
        res.pop();
    }
}
void hnsw_free(void* idx) { delete static_cast<WrapIndex*>(idx); }
}
