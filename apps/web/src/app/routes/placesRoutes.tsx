import { useParams } from "react-router";
import { getAppEnv } from "@/app/config/env";
import { useSession } from "@/app/providers/SessionContext";
import {
  DiscoverPage,
  MyPlacesPage,
  PlaceDetailsPage,
} from "@/features/places";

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

export function MyPlacesRoute() {
  const { httpClient, status, account } = useSession();
  return (
    <MyPlacesPage
      httpClient={httpClient}
      mapTileUrl={getAppEnv().mapTileUrl}
      sessionStatus={status}
      sessionUser={account}
    />
  );
}
