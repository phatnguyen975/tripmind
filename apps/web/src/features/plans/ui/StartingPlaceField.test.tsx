import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { useState } from "react";
import { describe, expect, it } from "vitest";
import { createHttpClient, createSessionManager } from "@/shared/api";
import { LocaleProvider, LOCALE_STORAGE_KEY } from "@/shared/i18n";
import type { ComboboxOption } from "@/shared/ui";
import { server } from "../../../../tests/support/server";
import { StartingPlaceField } from "./StartingPlaceField";

const api = "http://127.0.0.1:8080";
// Created per render: the client keeps the `fetch` it starts with, and MSW
// patches `fetch` only once the server listens.
const createClient = () =>
  createHttpClient({
    baseUrl: api,
    sessionManager: createSessionManager({ baseUrl: api }),
  });

function summary(id: string, nameVi: string, nameEn: string | null) {
  return {
    id,
    nameVi,
    nameEn,
    type: { code: "market", labelVi: "Chợ" },
    district: "Quận 1",
    priceLevel: 1,
    primaryImage: null,
  };
}

function servePlaces() {
  server.use(
    http.get(`${api}/places`, () =>
      HttpResponse.json({
        release: { version: "hcm-r1" },
        items: [
          summary("p017", "Chợ Bến Thành", "Ben Thanh Market"),
          summary("p020", "Bến Nhà Rồng", null),
        ],
        nextCursor: null,
      }),
    ),
  );
}

function Field() {
  const [client] = useState(createClient);
  const [value, setValue] = useState<ComboboxOption | null>(null);
  return (
    <>
      <StartingPlaceField client={client} value={value} onChange={setValue} />
      <span data-testid="value">{value?.id ?? "none"}</span>
    </>
  );
}

function renderIn(locale: "vi" | "en") {
  localStorage.setItem(LOCALE_STORAGE_KEY, locale);
  return render(
    <LocaleProvider>
      <Field />
    </LocaleProvider>,
  );
}

describe("StartingPlaceField", () => {
  it("labels places in English with the Vietnamese name as fallback", async () => {
    servePlaces();
    const user = userEvent.setup();
    renderIn("en");
    await user.type(
      screen.getByRole("combobox", { name: "Starting point" }),
      "ben",
    );
    const options = await screen.findAllByRole("option");
    expect(options.map((option) => option.textContent)).toEqual([
      "Ben Thanh Market",
      "Bến Nhà Rồng",
    ]);
    await user.click(options[0]!);
    expect(screen.getByTestId("value")).toHaveTextContent("p017");
  });

  it("labels places in Vietnamese", async () => {
    servePlaces();
    const user = userEvent.setup();
    renderIn("vi");
    await user.type(
      screen.getByRole("combobox", { name: "Điểm xuất phát" }),
      "ben",
    );
    const options = await screen.findAllByRole("option");
    expect(options.map((option) => option.textContent)).toEqual([
      "Chợ Bến Thành",
      "Bến Nhà Rồng",
    ]);
  });

  it("shows an unavailable place search as the source error", async () => {
    server.use(
      http.get(`${api}/places`, () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:places-unavailable",
            title: "Places are temporarily unavailable",
            status: 503,
            detail: "Try again later.",
          },
          { status: 503 },
        ),
      ),
    );
    const user = userEvent.setup();
    renderIn("en");
    await user.type(
      screen.getByRole("combobox", { name: "Starting point" }),
      "ben",
    );
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Places can't be searched right now.",
    );
    expect(screen.getByRole("button", { name: "Try again" })).toBeVisible();
  });
});
