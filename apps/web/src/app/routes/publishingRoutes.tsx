import { useParams } from "react-router";
import { useSession } from "@/app/providers/SessionContext";
import {
  MomentsPage,
  PostPage,
  PromotionDetailPage,
  PromotionsPage,
} from "@/features/publishing";

export function MomentsRoute() {
  const { httpClient, status, account } = useSession();
  return <MomentsPage client={httpClient} status={status} account={account} />;
}

export function PostRoute() {
  const { httpClient, status, account } = useSession();
  const { postId = "" } = useParams();
  return (
    <PostPage
      key={postId}
      client={httpClient}
      status={status}
      account={account}
      postId={postId}
    />
  );
}

export function PromotionsRoute() {
  const { httpClient, status, account } = useSession();
  return (
    <PromotionsPage client={httpClient} status={status} account={account} />
  );
}

export function PromotionDetailRoute() {
  const { httpClient, status, account } = useSession();
  const { postId = "" } = useParams();
  return (
    <PromotionDetailPage
      key={postId}
      client={httpClient}
      status={status}
      account={account}
      postId={postId}
    />
  );
}
