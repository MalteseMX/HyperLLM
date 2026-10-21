import { useQueries, useQuery } from '@tanstack/react-query'
import { listProviderModels, listProviders } from '@/lib/api/endpoints'
import type { Provider, ProviderModel } from '@/lib/api/types'

export interface ProviderModelRef {
  model: ProviderModel
  providerName: string
}

export function useProviderModelLookup() {
  const providersQuery = useQuery({
    queryKey: ['providers', 'options'],
    queryFn: () => listProviders({ limit: 200 }),
    staleTime: 60_000,
  })

  const providers: Provider[] = providersQuery.data?.items ?? []

  const modelQueries = useQueries({
    queries: providers.map((provider) => ({
      queryKey: ['provider', provider.id, 'models'],
      queryFn: () => listProviderModels(provider.id),
      staleTime: 60_000,
    })),
  })

  const byId = new Map<string, ProviderModelRef>()
  const modelsByProvider = new Map<string, ProviderModel[]>()
  const options: { value: string; label: string }[] = []

  providers.forEach((provider, index) => {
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
    modelsByProvider,
    byId,
    options,
    isLoading:
      providersQuery.isPending || modelQueries.some((query) => query.isPending),
  }
}
