import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { describe, expect, it, vi } from "vitest";
import type { HttpClient } from "@/shared/api";
import { LocaleProvider, useLocale } from "@/shared/i18n";
import { ThemeProvider } from "@/shared/ui";
import type { Post } from "../api/publishingSchemas";
import type { PostActions } from "../model/postActions";
import { PostCard } from "./PostCard";

const promotionPost: Post = {
  postId: "5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a24",
  kind: "promotion",
  revision: 1,
  author: { displayName: "Saigon Bites", avatarUrl: null },
  content: {
    type: "doc",
    content: [
      {
        type: "paragraph",
        content: [{ type: "text", text: "Weekend 20% off in District 1" }],
      },
    ],
  },
  images: [],
  publishedAt: "2026-12-13T07:30:00Z",
  editedAt: null,
  likeCount: 2,
  commentCount: 1,
  viewer: { likedByMe: false, canEdit: true, canWithdraw: true },
};

const actions: PostActions = {
  client: {} as HttpClient,
  signedIn: true,
  viewerKey: "viewer-1",
  offerSignIn: vi.fn(),
  signInAgain: vi.fn(),
  onGone: vi.fn(),
  announce: vi.fn(),
};

function LocaleEffect({ locale }: { locale: "vi" | "en" }) {
  const { setLocale } = useLocale();
  if (locale !== "vi") {
    setTimeout(() => setLocale(locale), 0);
  }
  return null;
}

function renderCard(post: Post, initialLocale: "vi" | "en" = "vi") {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter>
        <ThemeProvider>
          <LocaleProvider>
            <LocaleEffect locale={initialLocale} />
            <PostCard post={post} headingLevel={2} actions={actions} />
          </LocaleProvider>
        </ThemeProvider>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

describe("PostCard promotion support", () => {
  it("renders localized Quảng bá badge in Vietnamese and Ho Chi Minh City time", () => {
    renderCard(promotionPost, "vi");

    expect(screen.getByText("Quảng bá")).toBeInTheDocument();
    expect(screen.getByText("14:30", { exact: false })).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: /Thao tác khoảnh khắc/i }),
    ).not.toBeInTheDocument();
    expect(
      screen.getByRole("button", {
        name: "Thích bài quảng bá của Saigon Bites, 2 lượt thích",
      }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("link", {
        name: "Bình luận về bài quảng bá của Saigon Bites, 1 bình luận",
      }),
    ).toBeInTheDocument();
  });

  it("renders localized Promoted badge in English", async () => {
    renderCard(promotionPost, "en");

    expect(await screen.findByText("Promoted")).toBeInTheDocument();
    expect(
      screen.getByRole("button", {
        name: "Like Saigon Bites's promotion, 2 likes",
      }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("link", {
        name: "Comment on Saigon Bites's promotion, 1 comment",
      }),
    ).toBeInTheDocument();
  });
});
