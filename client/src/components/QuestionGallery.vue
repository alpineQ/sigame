<script setup lang="ts">
import { ref } from 'vue';

defineProps<{ images: string[] }>();
const viewer = ref<HTMLDialogElement>();
const selected = ref('');
function enlarge(id: string) {
  selected.value = id;
  viewer.value?.showModal();
}
</script>

<template>
  <div class="gallery">
    <button
      v-for="(id, i) in images"
      :key="i"
      :aria-label="'Увеличить фото ' + (i + 1)"
      @click="enlarge(id)"
    >
      <img :src="'/media/' + id" alt="" />
    </button>
    <dialog ref="viewer" @click="viewer?.close()">
      <img v-if="selected" :src="'/media/' + selected" alt="" />
      <button class="btn">Закрыть</button>
    </dialog>
  </div>
</template>

<style scoped>
.gallery {
  display: grid;
  width: 100%;
  min-width: 0;
  grid-template-columns: repeat(auto-fit, minmax(min(30%, 180px), 1fr));
  gap: 6px;
}
.gallery > button {
  min-width: 0;
  background: #070d21;
  border-radius: 10px;
  overflow: hidden;
  cursor: zoom-in;
}
img {
  display: block;
  width: 100%;
  max-height: 28dvh;
  object-fit: contain;
}
dialog {
  margin: auto;
  background: #070d21;
  color: var(--text);
  text-align: center;
  border: none;
  padding: 10px;
  border-radius: 14px;
}
dialog::backdrop {
  background: #000c;
}
dialog img {
  width: 90vw;
  max-height: 80dvh;
  margin-bottom: 10px;
}
</style>
