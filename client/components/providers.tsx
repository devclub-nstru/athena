"use client";

import {
  MutationCache,
  QueryCache,
  QueryClient,
  QueryClientProvider,
} from "@tanstack/react-query";
import { useState, type ReactNode } from "react";
import { isUnauthorizedError } from "@/lib/api";
import { authKeys } from "@/lib/queries/auth";

export function Providers({ children }: { children: ReactNode }) {
  const [queryClient] = useState(() => {
    const client = new QueryClient({
      queryCache: new QueryCache({
        onError: (error, query) => {
          if (
            isUnauthorizedError(error) &&
            query.queryKey[0] !== authKeys.me[0]
          ) {
            void client.invalidateQueries({ queryKey: authKeys.me });
          }
        },
      }),
      mutationCache: new MutationCache({
        onError: (error) => {
          if (isUnauthorizedError(error)) {
            void client.invalidateQueries({ queryKey: authKeys.me });
          }
        },
      }),
      defaultOptions: {
        queries: {
          staleTime: 15_000,
          retry: (failureCount, error) =>
            !isUnauthorizedError(error) && failureCount < 1,
          refetchOnWindowFocus: false,
        },
      },
    });
    return client;
  });

  return (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  );
}
