import type { Fixture, Submission } from "@/lib/api/client";

export function makeCaptionFixture(): Fixture {
  return {
    id: "caption-address",
    title: "Address in caption",
    description: "The caption itself names the restaurant and contains a street address.",
    payload: {
      url: "https://www.instagram.com/p/fixture-caption-address/",
      text: "Lunch at Joe's Pizza, 7 Carmine St, New York, NY 10014",
    },
    payloadTypes: ["url", "text"],
    evidenceProfile: ["caption"],
    evidenceItems: [
      {
        type: "caption",
        summary: "Caption contains the restaurant name and street address.",
        text: "Lunch at Joe's Pizza, 7 Carmine St, New York, NY 10014",
      },
    ],
    media: [],
    expectedExtraction: {
      restaurantName: "Joe's Pizza",
      address: "7 Carmine St, New York, NY 10014",
      evidenceTypeUsed: "caption",
      source: "mock",
    },
    expectedPin: {
      label: "Joe's Pizza",
      address: "7 Carmine St, New York, NY 10014",
      latitude: 40.730556,
      longitude: -74.00249,
    },
  };
}

export function makeImageFixture(): Fixture {
  return {
    id: "image-only",
    title: "Restaurant only visible in image",
    description: "The caption has no restaurant name; mock image evidence supplies the name.",
    payload: {
      url: "https://www.instagram.com/p/fixture-image-only/",
      text: "This place was unreal",
      media: [
        {
          kind: "image",
          fixtureAssetId: "storefront.png",
          label: "Fixture storefront image",
        },
      ],
    },
    payloadTypes: ["url", "text", "image"],
    evidenceProfile: ["image"],
    evidenceItems: [
      {
        type: "image",
        summary: 'Mock image analysis reads the storefront sign as "Lucali".',
        fixtureAssetId: "storefront.png",
      },
    ],
    media: [
      {
        assetId: "storefront.png",
        kind: "image",
        url: "/v1/fixtures/image-only/media/storefront.png",
        label: "Fixture storefront image",
      },
    ],
    expectedExtraction: {
      restaurantName: "Lucali",
      address: "575 Henry St, Brooklyn, NY 11231",
      evidenceTypeUsed: "image",
      source: "mock",
    },
    expectedPin: {
      label: "Lucali",
      address: "575 Henry St, Brooklyn, NY 11231",
      latitude: 40.6807,
      longitude: -73.9978,
    },
  };
}

export function makeSubmission(
  fixture: Fixture,
  overrides: Partial<Submission> = {},
): Submission {
  return {
    id: "11111111-1111-4111-8111-111111111111",
    createdAt: "2026-12-27T12:00:00Z",
    payload: fixture.payload,
    payloadTypes: fixture.payloadTypes,
    evidenceProfile: fixture.evidenceProfile,
    status: "resolved",
    mode: "mock",
    stages: [
      { name: "capture", status: "succeeded", source: "mock", summary: "Captured payload types" },
      { name: "classify_evidence", status: "succeeded", source: "mock", summary: "Mock evidence profile" },
      { name: "extract_candidate", status: "succeeded", source: "mock", summary: "Mock extraction" },
      { name: "resolve_restaurant", status: "succeeded", source: "mock", summary: "Mock resolution" },
      { name: "geocode", status: "succeeded", source: "mock", summary: "Mock coordinates" },
      { name: "create_pin", status: "succeeded", source: "mock", summary: "Mock pin created" },
    ],
    extraction: fixture.expectedExtraction,
    pin: fixture.expectedPin,
    ...overrides,
  };
}

export function makeRealSubmission(overrides: Partial<Submission> = {}): Submission {
  const caption = "Lunch at Joe's Pizza, 7 Carmine St, New York, NY 10014";
  return {
    id: "44444444-4444-4444-8444-444444444444",
    createdAt: "2026-12-27T13:00:00Z",
    payload: {
      url: "https://www.instagram.com/reel/Real123/",
      text: caption,
    },
    payloadTypes: ["url", "text"],
    evidenceProfile: ["caption"],
    status: "resolved",
    mode: "real",
    stages: [
      { name: "capture", status: "succeeded", source: "real", summary: "Captured real share URL" },
      { name: "fetch_caption", status: "succeeded", source: "real", summary: "Fetched caption from Instagram embed" },
      { name: "classify_evidence", status: "succeeded", source: "real", summary: "Real evidence profile: caption" },
      { name: "extract_candidate", status: "succeeded", source: "real", summary: "Real caption-address extraction" },
      { name: "fetch_profile", status: "skipped", source: "real", summary: "Not needed; caption address resolved" },
      { name: "fetch_website", status: "skipped", source: "real", summary: "Not needed; caption address resolved" },
      { name: "search_name_city", status: "skipped", source: "real", summary: "Not needed; caption address resolved" },
      { name: "resolve_restaurant", status: "succeeded", source: "real", summary: "Resolved restaurant candidate" },
      { name: "geocode", status: "succeeded", source: "real", summary: "Geocoded via OpenStreetMap" },
      { name: "create_pin", status: "succeeded", source: "real", summary: "Pin created" },
    ],
    extraction: {
      restaurantName: "Joe's Pizza",
      address: "7 Carmine St, New York, NY 10014",
      evidenceTypeUsed: "caption",
      source: "real",
    },
    pin: {
      label: "Joe's Pizza",
      address: "7 Carmine St, New York, NY 10014",
      latitude: 40.730556,
      longitude: -74.00249,
    },
    ...overrides,
  };
}
