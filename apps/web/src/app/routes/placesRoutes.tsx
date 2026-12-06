import { useParams } from "react-router";
import { getAppEnv } from "@/app/config/env";
import { useSession } from "@/app/providers/SessionContext";
import { DiscoverPage, PlaceDetailsPage } from "@/features/places";

export function DiscoverRoute() {
  const { httpClient } = useSession();
  return <DiscoverPage httpClient={httpClient} />;
}

export function PlaceDetailsRoute() {
  const { httpClient, status, account } = useSession();
  const { placeId = "" } = useParams();
  return (
    <PlaceDetailsPage
      httpClient={httpClient}
      placeId={placeId}
      mapTileUrl={getAppEnv().mapTileUrl}
      sessionStatus={status}
      sessionUser={account}
    />
  );
}
