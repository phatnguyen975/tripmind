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
    sessionVersion,
    isCurrentSession,
  } = useSession();
  return (
    <GroupsPage
      key={`${account?.id ?? "signed-out"}:${sessionVersion}`}
      status={status}
      account={account}
      client={httpClient}
      denied={groupsDenied}
      denyGroups={denyGroups}
      signOutLocal={signOutLocal}
      isCurrent={() => isCurrentSession(sessionVersion)}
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
    sessionVersion,
    isCurrentSession,
  } = useSession();
  const { groupId = "" } = useParams();
  return (
    <GroupDetailsPage
      key={`${account?.id ?? "signed-out"}:${sessionVersion}:${groupId}`}
      groupId={groupId}
      status={status}
      account={account}
      client={httpClient}
      denied={groupsDenied}
      denyGroups={denyGroups}
      signOutLocal={signOutLocal}
      isCurrent={() => isCurrentSession(sessionVersion)}
    />
  );
}
