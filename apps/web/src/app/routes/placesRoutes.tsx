import { useSession } from "@/app/providers/SessionContext";
import { DiscoverPage } from "@/features/places";

export function DiscoverRoute() {
  const { httpClient } = useSession();
  return <DiscoverPage httpClient={httpClient} />;
}
