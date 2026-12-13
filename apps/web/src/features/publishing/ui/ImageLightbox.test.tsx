import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "@/shared/i18n";
import { ImageLightbox } from "./ImageLightbox";

const images = [
  {
    imageId: "2c8f4a10-9e3b-4d7c-8a12-5f6e7d8c9b01",
    url: "https://media.example.test/promotions/1.jpg",
  },
  {
    imageId: "2c8f4a10-9e3b-4d7c-8a12-5f6e7d8c9b02",
    url: "https://media.example.test/promotions/2.jpg",
  },
  {
    imageId: "2c8f4a10-9e3b-4d7c-8a12-5f6e7d8c9b03",
    url: "https://media.example.test/promotions/3.jpg",
  },
];

describe("ImageLightbox", () => {
  it("renders nothing when initialIndex is null", () => {
    const { container } = render(
      <LocaleProvider>
        <ImageLightbox
          images={images}
          authorName="Saigon Bites"
          initialIndex={null}
          onClose={vi.fn()}
        />
      </LocaleProvider>,
    );

    expect(container).toBeEmptyDOMElement();
  });

  it("navigates with Previous/Next and ArrowLeft/ArrowRight, and closes on Escape", () => {
    const onClose = vi.fn();
    render(
      <LocaleProvider>
        <ImageLightbox
          images={images}
          authorName="Saigon Bites"
          initialIndex={0}
          onClose={onClose}
        />
      </LocaleProvider>,
    );

    const dialog = screen.getByRole("dialog");
    expect(dialog).toBeInTheDocument();
    expect(screen.getByText("1 / 3")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Ảnh tiếp theo" }));
    expect(screen.getByText("2 / 3")).toBeInTheDocument();

    fireEvent.keyDown(dialog, { key: "ArrowRight" });
    expect(screen.getByText("3 / 3")).toBeInTheDocument();

    fireEvent.keyDown(dialog, { key: "ArrowLeft" });
    expect(screen.getByText("2 / 3")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Ảnh trước" }));
    expect(screen.getByText("1 / 3")).toBeInTheDocument();

    fireEvent.keyDown(dialog, { key: "Escape" });
    expect(onClose).toHaveBeenCalledTimes(1);
  });
});
