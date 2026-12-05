import L from "leaflet";
import markerIcon2xUrl from "leaflet/dist/images/marker-icon-2x.png";
import markerIconUrl from "leaflet/dist/images/marker-icon.png";
import markerShadowUrl from "leaflet/dist/images/marker-shadow.png";
import "leaflet/dist/leaflet.css";
import { useEffect } from "react";
import { Circle, MapContainer, Marker, TileLayer, useMap } from "react-leaflet";

/** Leaflet finds its default icon by a relative path the bundler does not serve. */
const markerIcon = L.icon({
  iconUrl: markerIconUrl,
  iconRetinaUrl: markerIcon2xUrl,
  shadowUrl: markerShadowUrl,
  iconSize: [25, 41],
  iconAnchor: [12, 41],
  shadowSize: [41, 41],
});

const MAP_ZOOM = 16;
/** Radius of the ring that marks a street-precision location as approximate. */
const APPROXIMATE_RADIUS_METERS = 150;

export interface PlaceMapProps {
  latitude: number;
  longitude: number;
  approximate: boolean;
  tileUrl: string;
  /** Attribution as HTML: a fixed string built by the caller from messages. */
  attribution: string;
  /** Accessible name of the map. */
  label: string;
}

function MapLabel({ label }: { label: string }) {
  const map = useMap();
  useEffect(() => {
    const container = map.getContainer();
    container.setAttribute("role", "group");
    container.setAttribute("aria-label", label);
  }, [map, label]);
  return null;
}

/**
 * The map is supplementary: the address, coordinates and link beside it are
 * its text equivalent, so the marker is decorative and the wheel does not zoom.
 */
export function PlaceMap({
  latitude,
  longitude,
  approximate,
  tileUrl,
  attribution,
  label,
}: PlaceMapProps) {
  const center: [number, number] = [latitude, longitude];

  return (
    <MapContainer
      center={center}
      zoom={MAP_ZOOM}
      scrollWheelZoom={false}
      className="place-map z-0 h-64 w-full rounded-[var(--radius-surface)] border border-[var(--line)]/40"
    >
      <MapLabel label={label} />
      <TileLayer url={tileUrl} attribution={attribution} />
      {approximate ? (
        <Circle
          center={center}
          radius={APPROXIMATE_RADIUS_METERS}
          className="place-map-ring"
        />
      ) : null}
      <Marker
        position={center}
        icon={markerIcon}
        alt=""
        keyboard={false}
        interactive={false}
      />
    </MapContainer>
  );
}
