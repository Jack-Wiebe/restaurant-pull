"use client";

import L from "leaflet";
import { MapContainer, Marker, Popup, TileLayer } from "react-leaflet";
import type { PinMarker } from "@/lib/map/pins";

const markerIcon = L.divIcon({
  className: "restaurant-pin",
  html: '<span aria-hidden="true">●</span>',
  iconSize: [18, 18],
  iconAnchor: [9, 9],
  popupAnchor: [0, -10],
});

const DEFAULT_CENTER: [number, number] = [40.72, -73.99];

interface MapViewProps {
  pins: PinMarker[];
}

export default function MapView({ pins }: MapViewProps) {
  const center: [number, number] =
    pins.length > 0 ? [pins[0].latitude, pins[0].longitude] : DEFAULT_CENTER;

  return (
    <div className="map-wrap" data-testid="restaurant-map">
      <MapContainer
        center={center}
        zoom={11}
        scrollWheelZoom={false}
        style={{ height: "100%", width: "100%" }}
      >
        <TileLayer
          attribution='&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a> contributors'
          url="https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png"
        />
        {pins.map((pin) => (
          <Marker
            key={pin.id}
            position={[pin.latitude, pin.longitude]}
            icon={markerIcon}
          >
            <Popup>
              <strong>{pin.label}</strong>
              <br />
              {pin.address}
            </Popup>
          </Marker>
        ))}
      </MapContainer>
    </div>
  );
}
