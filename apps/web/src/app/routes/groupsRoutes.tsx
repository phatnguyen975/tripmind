import { useSession } from "@/app/providers/SessionContext";
import { GroupsPage } from "@/features/groups";

export function GroupsRoute() {
  const {
    status,
    account,
    httpClient,
    groupsDenied,
    denyGroups,
    signOutLocal,
  } = useSession();
  return (
    <GroupsPage
      status={status}
      account={account}
      client={httpClient}
      denied={groupsDenied}
      denyGroups={denyGroups}
      signOutLocal={signOutLocal}
    />
  );
}
