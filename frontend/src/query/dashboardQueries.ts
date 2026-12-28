import { useQuery } from "@tanstack/react-query";
import { useEffect, useRef } from "react";
import { fetchRepositories, fetchStaticVersionMeta, fetchTrackingTrends } from "../api/client";
import { isStaticVersion } from "../api/staticVersion";
import { queryKeys } from "./keys";
import { queryClient } from "./queryClient";

/**
 * StaticVersion only: reads api/meta.json so the header can show how old the
 * snapshot is. Disabled against the live backend, which has no /api/meta route.
 */
export function useStaticVersionMetaQuery() {
  return useQuery({
    queryKey: queryKeys.staticVersionMeta(),
    queryFn: fetchStaticVersionMeta,
    enabled: isStaticVersion,
    staleTime: Infinity,
    retry: false,
  });
}

/** Fetches org repositories — updates UI as soon as this query settles. */
export function useRepositoriesQuery() {
  return useQuery({
    queryKey: queryKeys.repositories(),
    queryFn: () => fetchRepositories(),
  });
}

/** Fetches monthly trends in parallel with repos (separate HTTP request). */
export function useTrackingTrendsQuery() {
  return useQuery({
    queryKey: queryKeys.trackingTrends(),
    queryFn: () => fetchTrackingTrends(),
  });
}

/** Re-run trends once repos are cached server-side (parallel first load may race). */
export function useRefetchTrackingTrendsAfterRepos(reposReady: boolean) {
  const didRefetch = useRef(false);

  useEffect(() => {
    if (!reposReady || didRefetch.current) return;
    didRefetch.current = true;
    void queryClient.invalidateQueries({ queryKey: queryKeys.trackingTrends() });
  }, [reposReady]);
}
