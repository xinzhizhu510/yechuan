<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { Eye, EyeOff, KeyRound, LockKeyhole, UserRound } from "@lucide/vue";
import IconButton from "@/components/IconButton.vue";
import { Input } from "@/components/ui/input";
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
} from "@/components/ui/input-group";

// 让 id、自动填充和错误描述直接关联到输入框，避免落在外层组合控件上。
defineOptions({ inheritAttrs: false });
const props = defineProps<{
  kind: "name" | "password" | "code";
  disabled?: boolean;
  plain?: boolean;
}>();
const value = defineModel<string>({ required: true });
const revealed = ref(false);
const type = computed(() =>
  props.kind === "name" || revealed.value ? "text" : "password",
);
const icons = { name: UserRound, password: LockKeyhole, code: KeyRound };
const toggleLabel = computed(
  () =>
    (revealed.value ? "隐藏" : "显示") +
    (props.kind === "code" ? "初始化码" : "密码"),
);
watch([() => props.disabled, () => props.kind], () => {
  revealed.value = false;
});
</script>

<template>
  <Input
    v-if="plain"
    v-model="value"
    v-bind="$attrs"
    :disabled="disabled"
    :type="type"
  />
  <InputGroup v-else :data-disabled="disabled">
    <InputGroupInput
      v-bind="$attrs"
      v-model="value"
      :disabled="disabled"
      :type="type"
    />
    <InputGroupAddon aria-hidden="true">
      <component :is="icons[kind]" />
    </InputGroupAddon>
    <InputGroupAddon v-if="kind !== 'name'" align="inline-end">
      <IconButton
        :label="toggleLabel"
        :disabled="disabled"
        @mousedown.prevent
        @click="revealed = !revealed"
      >
        <EyeOff v-if="revealed" /><Eye v-else />
      </IconButton>
    </InputGroupAddon>
  </InputGroup>
</template>
