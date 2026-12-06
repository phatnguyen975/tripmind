import { useSession } from "@/app/providers/SessionContext";
import { useParams } from "react-router";
import { GroupsPage, GroupDetailsPage, JoinPage } from "@/features/groups";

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

// The join page is not keyed by the session: the fragment is read and removed
// from the address once, before the session is restored, and a remount would
// lose that outcome.
export function JoinRoute() {
  const {
    status,
    account,
    httpClient,
    groupsDenied,
    denyGroups,
    signOutLocal,
    isCurrentSession,
    sessionVersion,
  } = useSession();
  return (
    <JoinPage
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
