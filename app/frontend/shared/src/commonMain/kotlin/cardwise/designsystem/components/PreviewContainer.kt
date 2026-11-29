package cardwise.designsystem.components

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import cardwise.designsystem.theme.CardwiseTheme

/** Wraps component previews in the theme, the screen background and some padding. */
@Composable
internal fun PreviewContainer(content: @Composable ColumnScope.() -> Unit) {
    CardwiseTheme {
        Column(
            Modifier.background(CardwiseTheme.colors.screen).padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
            content = content,
        )
    }
}
