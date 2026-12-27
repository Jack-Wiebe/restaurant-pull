"use client";

import dynamic from "next/dynamic";
import type { ComponentType } from "react";
import type { PinMarker } from "@/lib/map/pins";

const MapView = dynamic(() => import("./MapView"), {
  ssr: false,
  loading: () => <div className="map-placeholder">Loading map…</div>,
});

export interface MapComponentProps {
  pins: PinMarker[];
}

export const MapPanel: ComponentType<MapComponentProps> = ({ pins }) => {
  return <MapView pins={pins} />;
};
