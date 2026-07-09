package com.theokim.pgconsistency

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class ScenarioCatalogTest {
    @Test
    fun `scenario ids are unique and stable-looking`() {
        val ids = ScenarioCatalog.stableScenarios.map { it.id }

        assertEquals(ids.size, ids.toSet().size)
        assertTrue(ids.all { "-" in it })
    }

    @Test
    fun `first milestone covers transaction lock and index failures`() {
        val families = ScenarioCatalog.stableScenarios.map { it.family }.toSet()

        assertTrue("transaction" in families)
        assertTrue("lock" in families)
        assertTrue("index" in families)
    }
}
