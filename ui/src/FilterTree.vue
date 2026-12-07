<script setup>
defineProps({ title: String, groups: Array, parents: Set, leaves: Set })
const emit = defineEmits(['parent', 'leaf'])
</script>

<template>
  <section class="filter-tree" :aria-label="title">
    <h4>{{ title }}</h4>
    <slot />
    <ul v-if="groups.length" class="tree-roots">
      <li v-for="group in groups" :key="group.id">
        <label>
          <input
            type="checkbox"
            :checked="parents.has(group.id)"
            :indeterminate="!parents.has(group.id) && group.children.some((c) => leaves.has(c.id))"
            @change="emit('parent', group.id)"
          />
          {{ group.label }}
          <small
            >{{ group.count }}<template v-if="group.hidden"> · {{ group.hidden }} скрыто</template></small
          >
        </label>
        <ul v-if="group.children.length" class="tree-children">
          <li v-for="child in group.visibleChildren || group.children" :key="child.id">
            <label>
              <input
                type="checkbox"
                :checked="parents.has(group.id) || leaves.has(child.id)"
                :disabled="parents.has(group.id)"
                @change="emit('leaf', child.id)"
              />
              <span>
                {{ child.label }}
                <small v-if="child.detail">{{ child.detail }}</small>
              </span>
              <small v-if="child.count != null">{{ child.count }}</small>
              <small v-else-if="child.excludedByOtherRules || parents.has(group.id) || leaves.has(child.id)"
                >Исключён</small
              >
            </label>
          </li>
        </ul>
      </li>
    </ul>
    <p v-else class="hint">Совпадений нет.</p>
  </section>
</template>
