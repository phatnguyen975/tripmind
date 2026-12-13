import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "@/shared/i18n";
import { PromotionImageGallery } from "./PromotionImageGallery";

const makeImages = (count: number) =>
  Array.from({ length: count }, (_, index) => ({
    imageId: `2c8f4a10-9e3b-4d7c-8a12-5f6e7d8c9b0${index}`,
    url: `https://media.example.test/promotions/${index + 1}.jpg`,
  }));

function renderGallery(
  images: { imageId: string; url: string }[],
  onSelectImage = vi.fn(),
) {
  return {
    onSelectImage,
    ...render(
      <LocaleProvider>
        <PromotionImageGallery
          images={images}
          authorName="Saigon Bites"
          onSelectImage={onSelectImage}
        />
      </LocaleProvider>,
    ),
  };
}

describe("PromotionImageGallery", () => {
  it("renders nothing when images is empty", () => {
    const { container } = renderGallery([]);
    expect(container).toBeEmptyDOMElement();
  });

  it("renders 1-4 adaptive layouts with accessible labels and click index", () => {
    for (const count of [1, 2, 3, 4]) {
      const { unmount, onSelectImage } = renderGallery(makeImages(count));
      const buttons = screen.getAllByRole("button");
      expect(buttons).toHaveLength(count);

      const firstButton = buttons[0];
      expect(firstButton).toHaveAttribute(
        "aria-label",
        `Ảnh 1 / ${count} của Saigon Bites`,
      );
      expect(firstButton.className).toContain("min-h-11");
      expect(firstButton.className).toContain("min-w-11");

      fireEvent.click(buttons[count - 1]);
      expect(onSelectImage).toHaveBeenCalledWith(count - 1, buttons[count - 1]);
      unmount();
    }
  });
});
