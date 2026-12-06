import { useSession } from "@/app/providers/SessionContext";
import { useParams } from "react-router";
import { GroupsPage, GroupDetailsPage } from "@/features/groups";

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
      key={account?.id ?? "signed-out"}
      status={status}
      account={account}
      client={httpClient}
      denied={groupsDenied}
      denyGroups={denyGroups}
      signOutLocal={signOutLocal}
    />
  );
}

export function GroupDetailsRoute() {
  const {
    status,
    account,
    httpClient,
    groupsDenied,
    denyGroups,
    signOutLocal,
  } = useSession();
  const { groupId = "" } = useParams();
  return (
    <GroupDetailsPage
      key={`${account?.id ?? "signed-out"}:${groupId}`}
      groupId={groupId}
      status={status}
      account={account}
      client={httpClient}
      denied={groupsDenied}
      denyGroups={denyGroups}
      signOutLocal={signOutLocal}
    />
  );
}
