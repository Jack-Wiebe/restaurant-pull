import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import type { PinMarker } from "@/lib/map/pins";

vi.mock("leaflet", () => ({
  default: {
    divIcon: vi.fn(() => ({ fakeIcon: true })),
  },
}));

vi.mock("react-leaflet", () => ({
  MapContainer: ({ children }: { children: ReactNode }) => (
    <div data-testid="leaflet-map">{children}</div>
  ),
  TileLayer: ({ url }: { url: string }) => (
    <div data-testid="tile-layer" data-url={url} />
  ),
  Marker: ({
    children,
    position,
  }: {
    children: ReactNode;
    position: [number, number];
  }) => (
    <div
      data-testid="leaflet-marker"
      data-lat={position[0]}
      data-lng={position[1]}
    >
      {children}
    </div>
  ),
  Popup: ({ children }: { children: ReactNode }) => (
    <div data-testid="leaflet-popup">{children}</div>
  ),
}));

import MapView from "./MapView";

const pins: PinMarker[] = [
  {
    id: "11111111-1111-4111-8111-111111111111",
    submissionId: "11111111-1111-4111-8111-111111111111",
    label: "Joe's Pizza",
    address: "7 Carmine St, New York, NY 10014",
    latitude: 40.730556,
    longitude: -74.00249,
  },
  {
    id: "22222222-2222-4222-8222-222222222222",
    submissionId: "22222222-2222-4222-8222-222222222222",
    label: "Lucali",
    address: "575 Henry St, Brooklyn, NY 11231",
    latitude: 40.6807,
    longitude: -73.9978,
  },
];

describe("MapView", () => {
  it("renders an OpenStreetMap tile layer and a marker popup per pin", () => {
    render(<MapView pins={pins} />);

    expect(screen.getByTestId("leaflet-map")).toBeInTheDocument();
    expect(screen.getByTestId("tile-layer")).toHaveAttribute(
      "data-url",
      "https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png",
    );

    const markers = screen.getAllByTestId("leaflet-marker");
    expect(markers).toHaveLength(2);
    expect(markers[0]).toHaveAttribute("data-lat", "40.730556");
    expect(markers[0]).toHaveAttribute("data-lng", "-74.00249");
    expect(markers[0]).toHaveTextContent("Joe's Pizza");
    expect(markers[0]).toHaveTextContent("7 Carmine St, New York, NY 10014");
    expect(markers[1]).toHaveTextContent("Lucali");
    expect(markers[1]).toHaveTextContent("575 Henry St, Brooklyn, NY 11231");
  });

  it("renders the map with no markers when there are no pins", () => {
    render(<MapView pins={[]} />);
    expect(screen.getByTestId("leaflet-map")).toBeInTheDocument();
    expect(screen.queryByTestId("leaflet-marker")).not.toBeInTheDocument();
  });
});
