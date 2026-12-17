// The V3 inference image needs only the standard 54-card game, not the training variants.
#define NANOPOKERLIB_IMPLEMENTATION
#include "games/doudizhu/doudizhu_bindings.hpp"

PYBIND11_MODULE(nanopokerlib, module) {
    nanopokerlib::bind_numpy_wrappers(module);
    auto game = module.def_submodule("doudizhu");
    nanopokerlib::init_doudizhu_bindings<nanopokerlib::doudizhu::DouDiZhu>(game);
}
