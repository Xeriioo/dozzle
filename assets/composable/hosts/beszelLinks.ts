import type { Container } from "@/models/Container";
import type { RouteLocationRaw } from "vue-router";

/**
 * Where a container Beszel names on a machine leads in Dozzle: its log page.
 * Beszel knows containers by name, so the match is the name on the Dozzle host
 * the machine maps to, the running one when an old copy is still listed.
 * Undefined when Dozzle does not show that container to this user.
 */
export function useBeszelContainerLinks(hostId: MaybeRefOrGetter<string | undefined>) {
  const { containersByHost } = storeToRefs(useContainerStore());
  const byName = computed(() => {
    const map = new Map<string, Container>();
    const host = toValue(hostId);
    if (!host) return map;
    for (const c of containersByHost.value[host] ?? []) {
      const seen = map.get(c.name);
      if (!seen || (seen.state !== "running" && c.state === "running")) map.set(c.name, c);
    }
    return map;
  });
  return (name: string): RouteLocationRaw | undefined => {
    const container = byName.value.get(name);
    return container ? { name: "/container/[id]", params: { id: container.id } } : undefined;
  };
}
