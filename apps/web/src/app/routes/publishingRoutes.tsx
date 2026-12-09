import { useSession } from "@/app/providers/SessionContext";
import { MomentsPage } from "@/features/publishing";

export function MomentsRoute() {
  const { httpClient, status, account } = useSession();
  return <MomentsPage client={httpClient} status={status} account={account} />;
}
