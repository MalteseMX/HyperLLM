import { useQueries, useQuery } from '@tanstack/react-query'
import { listProviderModels, listProviders } from '@/lib/api/endpoints'
import { loadAllOptions } from '@/lib/api/pagination'
import type { Provider, ProviderModel } from '@/lib/api/types'

export interface ProviderModelRef {
  model: ProviderModel
  providerName: string
}

export function useProviderModelLookup(providerId?: string) {
  const providersQuery = useQuery({
    queryKey: ['providers', 'options'],
    queryFn: ({ signal }) => loadAllOptions(listProviders, signal),
    staleTime: 60_000,
  })

  const providers: Provider[] = providersQuery.data ?? []

  const modelProviders = providerId === undefined
    ? providers
    : providers.filter((provider) => provider.id === providerId)

  const modelQueries = useQueries({
    queries: modelProviders.map((provider) => ({
      queryKey: ['provider', provider.id, 'models'],
      queryFn: () => listProviderModels(provider.id),
      staleTime: 60_000,
    })),
  })

  const byId = new Map<string, ProviderModelRef>()
  const modelsByProvider = new Map<string, ProviderModel[]>()
  const options: { value: string; label: string }[] = []

  modelProviders.forEach((provider, index) => {
    const models = modelQueries[index]?.data ?? []
    modelsByProvider.set(provider.id, models)
    for (const model of models) {
      byId.set(model.id, { model, providerName: provider.name })
      options.push({
        value: model.id,
        label: `${provider.name} / ${model.upstreamModel}`,
      })
    }
  })

  return {
    providers,
    providersQuery,
    modelQueriesByProvider: new Map(
      modelProviders.map((provider, index) => [provider.id, modelQueries[index]] as const),
    ),
    modelsByProvider,
    byId,
    options,
    isLoading:
      providersQuery.isPending || modelQueries.some((query) => query.isPending),
  }
}
