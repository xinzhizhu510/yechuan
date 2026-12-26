import {
  defineAsyncComponent,
  defineComponent,
  h,
  type AsyncComponentLoader,
  type Component,
} from "vue";
import LoadError from "@/components/LoadError.vue";
import PageSkeleton from "@/components/PageSkeleton.vue";

// 旧页面引用的分包在部署后可能已失效。仅由用户确认刷新，避免自动丢弃输入。
const PageLoadError = defineComponent({
  inheritAttrs: false,
  setup: () => () =>
    h(LoadError, {
      error: "页面资源加载失败。重新加载将刷新整个页面，请先保存未提交的内容。",
      onRetry: () => window.location.reload(),
    }),
});

export function defineAsyncPage<T extends Component>(
  loader: AsyncComponentLoader<T>,
) {
  // 延迟由 Skeleton 统一控制，避免异步组件再等一次。
  return defineAsyncComponent<T>({
    loader,
    loadingComponent: PageSkeleton,
    errorComponent: PageLoadError,
    delay: 0,
  });
}
