import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, within } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import {
  placeDetails,
  placeImage,
  PLACES_BASE_URL,
  pricedOption,
} from "../../../tests/support/places";
import { server } from "../../../tests/support/server";
import { createHttpClient, createSessionManager } from "@/shared/api";
import { LocaleProvider } from "@/shared/i18n";
import { DEFAULT_PLACE_IMAGE_URL } from "./model/placePresentation";
import { PlaceDetailsPage } from "./pages/PlaceDetailsPage";

const PLACE_NAME = "Museum of Vietnamese History - Ho Chi Minh City";

function renderDetails(placeId: string) {
  localStorage.clear();
  localStorage.setItem("tripmind-locale", "en");
  const httpClient = createHttpClient({
    baseUrl: PLACES_BASE_URL,
    sessionManager: createSessionManager({ baseUrl: PLACES_BASE_URL }),
  });
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={queryClient}>
      <LocaleProvider>
        <MemoryRouter>
          <PlaceDetailsPage
            httpClient={httpClient}
            placeId={placeId}
            mapTileUrl="https://tiles.test/{z}/{x}/{y}.png"
          />
        </MemoryRouter>
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

function serve(body: Record<string, unknown>) {
  server.use(
    http.get(`${PLACES_BASE_URL}/places/:placeId`, () =>
      HttpResponse.json(body),
    ),
  );
}

const first = placeImage("p002", {
  url: "https://media.tripmind.example/checked-data/hcm-r1/images/p002/1.jpg",
  author: "Author One",
  license: "CC BY-SA 4.0",
  licenseUrl: "https://creativecommons.org/licenses/by-sa/4.0/",
  sourcePageUrl: "https://commons.example.org/wiki/File:One.jpg",
});
const second = placeImage("p002", {
  url: "https://media.tripmind.example/checked-data/hcm-r1/images/p002/2.jpg",
  author: "Author Two",
  license: "Public domain",
  licenseUrl: null,
  sourcePageUrl: "https://commons.example.org/wiki/File:Two.jpg",
});

const p002 = () =>
  placeDetails("p002", {
    nameEn: PLACE_NAME,
    images: [first, second],
    pricedOptions: [pricedOption("m901", { name: "Vé tham quan" })],
  });

async function photos() {
  await screen.findByRole("heading", { level: 1, name: PLACE_NAME });
  const gallery = screen.getByRole("region", { name: "Photos" });
  return { gallery, figures: within(gallery).getAllByRole("figure") };
}

describe("approved photos (T05.3-A)", () => {
  it("shows every image in the response order, each in a 4:3 area named for the place", async () => {
    serve(p002());

    renderDetails("p002");
    const { figures } = await photos();

    expect(figures).toHaveLength(1);
    const firstImage = within(figures[0]).getByRole("img", {
      name: PLACE_NAME,
    });
    expect(firstImage.getAttribute("src")).toEqual(first.url);
    expect(firstImage).toHaveAttribute("width", "400");
    expect(firstImage).toHaveAttribute("height", "300");
    expect(firstImage.className).toContain("aspect-[4/3]");
    screen.getByRole("button", { name: "Photos 2/2" }).click();
    const nextFigures = (await photos()).figures;
    const secondImage = within(nextFigures[0]).getByRole("img", {
      name: PLACE_NAME,
    });
    expect(secondImage.getAttribute("src")).toEqual(second.url);
    expect(secondImage).toHaveAttribute("width", "400");
    expect(secondImage).toHaveAttribute("height", "300");
    expect(secondImage.className).toContain("aspect-[4/3]");
  });

  it("shows each author, a linked license and a source page link", async () => {
    serve(p002());

    renderDetails("p002");
    const { figures } = await photos();

    const [one] = figures;
    expect(within(one).getByText(/Photo by Author One/)).toBeVisible();
    expect(
      within(one).getByRole("link", { name: "CC BY-SA 4.0" }),
    ).toHaveAttribute(
      "href",
      "https://creativecommons.org/licenses/by-sa/4.0/",
    );
    expect(
      within(one).getByRole("link", { name: "Source page" }),
    ).toHaveAttribute("href", "https://commons.example.org/wiki/File:One.jpg");
    screen.getByRole("button", { name: "Photos 2/2" }).click();
    const two = (await photos()).figures[0];
    expect(within(two).getByText(/Photo by Author Two/)).toBeVisible();
    expect(within(two).getByText("Public domain")).toBeVisible();
    expect(
      within(two).queryByRole("link", { name: "Public domain" }),
    ).toBeNull();
    expect(
      within(two).getByRole("link", { name: "Source page" }),
    ).toHaveAttribute("href", "https://commons.example.org/wiki/File:Two.jpg");
  });
});

describe("default image (T05.3-B)", () => {
  it("shows the default image without attribution when there are no images", async () => {
    serve(placeDetails("p019", { nameEn: PLACE_NAME, images: [] }));

    renderDetails("p019");
    const { gallery, figures } = await photos();

    expect(figures).toHaveLength(1);
    const image = gallery.querySelector("img");
    expect(image).toHaveAttribute("src", DEFAULT_PLACE_IMAGE_URL);
    expect(image).toHaveAttribute("alt", "");
    expect(within(gallery).getByText("No approved photo yet")).toBeVisible();
    expect(within(gallery).queryByText(/Photo by/)).toBeNull();
    expect(within(gallery).queryByRole("link")).toBeNull();
  });
});

describe("image failure (T05.3-C)", () => {
  it("replaces a failed image with the default image and drops its attribution", async () => {
    serve(p002());

    renderDetails("p002");
    const { gallery, figures } = await photos();
    fireEvent.error(within(figures[0]).getByRole("img"));

    const [one] = within(gallery).getAllByRole("figure");
    const replaced = one.querySelector("img");
    expect(replaced).toHaveAttribute("src", DEFAULT_PLACE_IMAGE_URL);
    expect(replaced).toHaveAttribute("alt", "");
    expect(within(one).getByText("No approved photo yet")).toBeVisible();
    expect(within(one).queryByText(/Author One/)).toBeNull();
    expect(within(one).queryByRole("link")).toBeNull();
    screen.getByRole("button", { name: "Photos 2/2" }).click();
    const two = (await photos()).figures[0];
    expect(within(two).getByRole("img", { name: PLACE_NAME })).toHaveAttribute(
      "src",
      second.url,
    );
    expect(within(two).getByText(/Photo by Author Two/)).toBeVisible();
  });

  it("keeps the rest of the page rendered", async () => {
    serve(p002());

    renderDetails("p002");
    const { figures } = await photos();
    fireEvent.error(within(figures[0]).getByRole("img"));

    expect(screen.getByRole("region", { name: "Opening hours" })).toBeVisible();
    expect(
      screen.getByRole("list", { name: "Tickets, items and services" }),
    ).toBeVisible();
    expect(screen.getByRole("region", { name: "Location" })).toBeVisible();
    expect(screen.getByRole("link", { name: "example.org" })).toBeVisible();
  });

  it("does not treat the default image as a failed image", async () => {
    serve(p002());

    renderDetails("p002");
    const { gallery, figures } = await photos();
    const image = within(figures[0]).getByRole("img");
    fireEvent.error(image);
    const replaced = within(gallery)
      .getAllByRole("figure")[0]
      .querySelector("img")!;
    fireEvent.error(replaced);
    fireEvent.error(replaced);

    const [one] = within(gallery).getAllByRole("figure");
    expect(one.querySelector("img")).toHaveAttribute(
      "src",
      DEFAULT_PLACE_IMAGE_URL,
    );
    expect(within(one).getAllByText("No approved photo yet")).toHaveLength(1);
  });
});
