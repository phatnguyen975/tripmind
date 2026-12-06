import L from "leaflet";
import "leaflet/dist/leaflet.css";
import "./placeMap.css";
import { useEffect } from "react";
import {
  AttributionControl,
  Circle,
  MapContainer,
  Marker,
  TileLayer,
  useMap,
  ZoomControl,
} from "react-leaflet";
import type { VisitedPlaceItem } from "../model/placeActivitySchema";

const DEFAULT_ZOOM = 13;
const APPROXIMATE_RADIUS_METERS = 150;
const LEAFLET_TITLE = "A JavaScript library for interactive maps";
const defaultPrefix = String(L.Control.Attribution.prototype.options.prefix);

function localizedPrefix(libraryTitle: string): string {
  return defaultPrefix.replace(
    `title="${LEAFLET_TITLE}"`,
    `title="${libraryTitle}"`,
  );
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

function FitVisitedBounds({ items }: { items: VisitedPlaceItem[] }) {
  const map = useMap();
  useEffect(() => {
    if (items.length === 0) return;
    if (items.length === 1) {
      map.setView(
        [items[0].location.latitude, items[0].location.longitude],
        15,
      );
      return;
    }
    const bounds = L.latLngBounds(
      items.map((item) => [item.location.latitude, item.location.longitude]),
    );
    map.fitBounds(bounds, { padding: [32, 32], maxZoom: 15 });
  }, [items, map]);
  return null;
}

function createNumberedIcon(number: number, selected: boolean) {
  return L.divIcon({
    className: "visited-pin-wrapper",
    html: `<span class="inline-flex h-7 w-7 items-center justify-center rounded-full border-2 text-xs font-bold shadow ${
      selected
        ? "border-white bg-[var(--route)] text-white"
        : "border-[var(--route)] bg-white text-[var(--route)]"
    }">${number}</span>`,
    iconSize: [28, 28],
    iconAnchor: [14, 14],
  });
}

export interface VisitedMapProps {
  items: VisitedPlaceItem[];
  selectedIndex: number;
  onSelect: (index: number) => void;
  getPlaceName: (item: VisitedPlaceItem) => string;
  tileUrl: string;
  attribution: string;
  label: string;
  controls: {
    zoomIn: string;
    zoomOut: string;
    libraryTitle: string;
  };
}

export function VisitedMap({
  items,
  selectedIndex,
  onSelect,
  getPlaceName,
  tileUrl,
  attribution,
  label,
  controls,
}: VisitedMapProps) {
  const center: [number, number] =
    items.length > 0
      ? [items[0].location.latitude, items[0].location.longitude]
      : [10.7769, 106.7009];

  return (
    <div className="relative">
      <MapContainer
        center={center}
        zoom={DEFAULT_ZOOM}
        scrollWheelZoom={false}
        zoomControl={false}
        attributionControl={false}
        className="place-map z-0 h-80 w-full rounded-[var(--radius-surface)] border border-[var(--line)]/40 min-[900px]:h-[28rem]"
      >
        <MapLabel label={label} />
        <FitVisitedBounds items={items} />
        <ZoomControl
          zoomInTitle={controls.zoomIn}
          zoomOutTitle={controls.zoomOut}
        />
        <AttributionControl prefix={localizedPrefix(controls.libraryTitle)} />
        <TileLayer url={tileUrl} attribution={attribution} />
        {items.map((item, index) => {
          const pos: [number, number] = [
            item.location.latitude,
            item.location.longitude,
          ];
          const isSelected = index === selectedIndex;
          return (
            <div key={item.id}>
              {item.location.precision === "street" ? (
                <Circle
                  center={pos}
                  radius={APPROXIMATE_RADIUS_METERS}
                  className="place-map-ring"
                />
              ) : null}
              <Marker
                position={pos}
                icon={createNumberedIcon(index + 1, isSelected)}
                alt={`${index + 1}. ${getPlaceName(item)}`}
                eventHandlers={{
                  click: () => onSelect(index),
                }}
              />
            </div>
          );
        })}
      </MapContainer>

      <div className="sr-only" aria-label={label}>
        {items.map((item, index) => (
          <button
            key={item.id}
            type="button"
            aria-pressed={index === selectedIndex}
            onClick={() => onSelect(index)}
          >
            {index + 1}. {getPlaceName(item)}
          </button>
        ))}
      </div>
    </div>
  );
}
