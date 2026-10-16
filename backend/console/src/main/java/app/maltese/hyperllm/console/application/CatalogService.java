package app.maltese.hyperllm.console.application;

import app.maltese.hyperllm.common.error.ApiException;
import app.maltese.hyperllm.common.error.ErrorCode;
import app.maltese.hyperllm.console.dto.CatalogDtos;
import app.maltese.hyperllm.domain.catalog.CatalogStatus;
import app.maltese.hyperllm.domain.catalog.DownstreamModel;
import app.maltese.hyperllm.domain.catalog.ModelCatalogRepository;
import app.maltese.hyperllm.domain.catalog.ModelGroup;
import org.springframework.stereotype.Service;

import java.util.ArrayList;
import java.util.List;

@Service
public class CatalogService {

    private final ModelCatalogRepository catalog;

    public CatalogService(ModelCatalogRepository catalog) {
        this.catalog = catalog;
    }

    public List<CatalogDtos.ModelResponse> listModels() {
        List<CatalogDtos.ModelResponse> result = new ArrayList<>();
        for (ModelGroup group : catalog.listGroups()) {
            if (group.status() != CatalogStatus.ACTIVE) {
                continue;
            }
            for (DownstreamModel model : catalog.listDownstreamByGroup(group.id())) {
                if (model.status() == CatalogStatus.ACTIVE) {
                    result.add(map(group, model));
                }
            }
        }
        return List.copyOf(result);
    }

    public CatalogDtos.ModelResponse getModel(String name) {
        DownstreamModel model = catalog.findDownstreamByName(name)
                .orElseThrow(() -> new ApiException(
                        ErrorCode.NOT_FOUND, "downstream model not found"));
        if (model.status() != CatalogStatus.ACTIVE) {
            throw new ApiException(ErrorCode.NOT_FOUND, "downstream model not found");
        }
        ModelGroup group = catalog.findGroupById(model.modelGroupId())
                .orElseThrow(() -> new ApiException(ErrorCode.NOT_FOUND, "model group not found"));
        return map(group, model);
    }

    private static CatalogDtos.ModelResponse map(ModelGroup group, DownstreamModel model) {
        return new CatalogDtos.ModelResponse(
                model.id(),
                model.modelGroupId(),
                group.name(),
                model.name(),
                model.displayName(),
                model.capabilities().value().values(),
                model.status().wireValue());
    }
}
