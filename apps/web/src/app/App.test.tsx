import { render, screen } from "@testing-library/react";
import { expect, it } from "vitest";
import App from "@/app/App";

it("renders the TripMind page heading", () => {
  render(<App />);
  expect(
    screen.getByRole("heading", { level: 1, name: "TripMind" }),
  ).toBeVisible();
});
